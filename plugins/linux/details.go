package main

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Einzelheiten eines Geräts (Hardware, Prozesse, Dienste), auf Abruf frisch gelesen und nirgends
// gespeichert. Die Skripte sind nur lesend und brauchen kein root; was root braucht (etwa die
// Seriennummer), fehlt dann einfach. Abschnitte der Ausgabe beginnen mit "@@<name>".

// sections zerlegt eine Ausgabe in ihre Abschnitte.
func sections(out string) map[string]string {
	res := map[string]string{}
	name := ""
	var b strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if n, ok := strings.CutPrefix(line, "@@"); ok {
			if name != "" {
				res[name] = b.String()
			}
			name = strings.TrimSpace(n)
			b.Reset()
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if name != "" {
		res[name] = b.String()
	}
	return res
}

func lines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func toInt(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

// --- Hardware ---

const hardwareScript = "# ferrumtix:hardware\n" + pathPrefix + `
echo "@@dmi"
for f in sys_vendor product_name board_vendor board_name bios_vendor bios_version bios_date; do echo "$f=$(cat /sys/class/dmi/id/$f 2>/dev/null)"; done
if [ -r /proc/device-tree/model ]; then echo "product_name=$(tr -d '\0' </proc/device-tree/model)"; fi
if [ -r /proc/sys/kernel/syno_hw_version ]; then echo "product_name=Synology $(cat /proc/sys/kernel/syno_hw_version)"; fi
echo "virt=$(systemd-detect-virt 2>/dev/null)"
echo "@@cpu"
lscpu 2>/dev/null || grep -m1 '^model name' /proc/cpuinfo
echo "@@mem"
awk '/^MemTotal:/{printf "%.0f\n", $2*1024}' /proc/meminfo
echo "@@disks"
lsblk -dn -b -P -o NAME,SIZE,ROTA,TYPE,TRAN,MODEL 2>/dev/null
echo "@@pci"
lspci 2>/dev/null | grep -Ei 'vga|3d controller|display|ethernet|network|sata|raid|nvme|non-volatile'
echo "@@net"
ip -o addr show 2>/dev/null | awk '{print $2"|"$3"|"$4}'
echo "@@mac"
for d in /sys/class/net/*; do echo "${d##*/}|$(cat $d/address 2>/dev/null)|$(cat $d/speed 2>/dev/null)|$(cat $d/operstate 2>/dev/null)|$([ -e $d/device ] && echo 1)"; done
echo "@@temp"
for h in /sys/class/hwmon/hwmon*; do n=$(cat $h/name 2>/dev/null); for t in $h/temp*_input; do [ -r "$t" ] || continue; l=$(cat "${t%_input}_label" 2>/dev/null); echo "$n|$l|$(cat $t 2>/dev/null)"; done; done
true
`

// HwDisk, HwNet und HwTemp sind Teile der Hardware.
type HwDisk struct {
	Name  string `json:"name"`
	Model string `json:"model"`
	Size  int64  `json:"size"`
	Kind  string `json:"kind"` // nvme, ssd, hdd, virtual
}
type HwNet struct {
	Name  string   `json:"name"`
	MAC   string   `json:"mac"`
	Speed int      `json:"speed,omitempty"` // Mbit/s
	Up    bool     `json:"up"`
	Addrs []string `json:"addrs"`
}
type HwTemp struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// Hardware ist das Ergebnis von hardwareScript.
type Hardware struct {
	Vendor  string   `json:"vendor"`
	Product string   `json:"product"`
	Board   string   `json:"board"`
	BIOS    string   `json:"bios"`
	Virt    string   `json:"virt"`
	CPU     string   `json:"cpu"`
	Sockets int      `json:"sockets"`
	Cores   int      `json:"cores"`
	Threads int      `json:"threads"`
	MaxMHz  int      `json:"maxMhz,omitempty"`
	Memory  int64    `json:"memory"`
	Disks   []HwDisk `json:"disks"`
	Nets    []HwNet  `json:"nets"`
	PCI     []string `json:"pci"`
	Temps   []HwTemp `json:"temps"`
}

var lsblkField = regexp.MustCompile(`([A-Z]+)="([^"]*)"`)

// meaningless sind Platzhalter, die Hersteller im BIOS stehen lassen.
func meaningful(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "to be filled by o.e.m.", "system manufacturer", "system product name", "default string", "not specified", "none", "unknown", "o.e.m.", "standard":
		return ""
	}
	return strings.TrimSpace(s)
}

func parseHardware(out string) Hardware {
	sec := sections(out)
	hw := Hardware{Disks: []HwDisk{}, Nets: []HwNet{}, PCI: []string{}, Temps: []HwTemp{}}
	dmi := map[string]string{}
	for _, l := range lines(sec["dmi"]) {
		k, v, _ := strings.Cut(l, "=")
		if v = meaningful(v); v != "" || k == "virt" {
			dmi[k] = v
		}
	}
	hw.Vendor, hw.Product, hw.Virt = dmi["sys_vendor"], dmi["product_name"], dmi["virt"]
	hw.Board = strings.TrimSpace(dmi["board_vendor"] + " " + dmi["board_name"])
	hw.BIOS = strings.TrimSpace(dmi["bios_vendor"] + " " + dmi["bios_version"])
	if hw.BIOS != "" && dmi["bios_date"] != "" {
		hw.BIOS += " (" + dmi["bios_date"] + ")"
	}
	perSocket, perCore := 0, 1
	for _, l := range lines(sec["cpu"]) {
		k, v, _ := strings.Cut(l, ":")
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "model name":
			if hw.CPU == "" {
				hw.CPU = v
			}
		case "cpu(s)":
			hw.Threads = int(toInt(v))
		case "socket(s)":
			hw.Sockets = int(toInt(v))
		case "core(s) per socket":
			perSocket = int(toInt(v))
		case "thread(s) per core":
			perCore = max(1, int(toInt(v)))
		case "cpu max mhz":
			f, _ := strconv.ParseFloat(v, 64)
			hw.MaxMHz = int(f)
		}
	}
	hw.Cores = perSocket * max(1, hw.Sockets)
	if hw.Cores == 0 {
		hw.Cores = hw.Threads / perCore
	}
	hw.Memory = toInt(sec["mem"])
	for _, l := range lines(sec["disks"]) {
		f := map[string]string{}
		for _, m := range lsblkField.FindAllStringSubmatch(l, -1) {
			f[m[1]] = m[2]
		}
		size := toInt(f["SIZE"])
		n := f["NAME"]
		if f["TYPE"] != "disk" || size == 0 || strings.HasPrefix(n, "zram") || strings.HasPrefix(n, "loop") || strings.HasPrefix(n, "zd") || strings.HasPrefix(n, "nbd") {
			continue
		}
		kind := "ssd"
		switch {
		case strings.HasPrefix(n, "vd") || strings.HasPrefix(n, "xvd") || strings.Contains(f["MODEL"], "QEMU") || strings.Contains(f["MODEL"], "Virtual"):
			kind = "virtual"
		case strings.HasPrefix(n, "nvme"):
			kind = "nvme"
		case f["ROTA"] == "1":
			kind = "hdd"
		}
		hw.Disks = append(hw.Disks, HwDisk{Name: n, Model: strings.TrimSpace(f["MODEL"]), Size: size, Kind: kind})
	}
	addrs := map[string][]string{}
	for _, l := range lines(sec["net"]) {
		if f := strings.Split(l, "|"); len(f) == 3 && strings.HasPrefix(f[1], "inet") && !strings.HasPrefix(f[2], "fe80:") {
			addrs[f[0]] = append(addrs[f[0]], f[2])
		}
	}
	for _, l := range lines(sec["mac"]) {
		f := strings.Split(l, "|")
		if len(f) != 5 || f[0] == "lo" || (f[4] != "1" && len(addrs[f[0]]) == 0) {
			continue
		}
		n := HwNet{Name: f[0], MAC: f[1], Up: f[3] == "up", Addrs: addrs[f[0]]}
		if n.Addrs == nil {
			n.Addrs = []string{}
		}
		if sp := toInt(f[2]); sp > 0 && sp < 1000000 {
			n.Speed = int(sp)
		}
		hw.Nets = append(hw.Nets, n)
	}
	for _, l := range lines(sec["pci"]) {
		// "01:00.0 VGA compatible controller: ..." ohne die Adresse.
		if _, rest, ok := strings.Cut(l, " "); ok {
			hw.PCI = append(hw.PCI, rest)
		}
	}
	for _, l := range lines(sec["temp"]) {
		f := strings.Split(l, "|")
		if len(f) != 3 {
			continue
		}
		v := float64(toInt(f[2])) / 1000
		if v <= 0 || v > 150 {
			continue
		}
		hw.Temps = append(hw.Temps, HwTemp{Name: strings.TrimSpace(f[0] + " " + f[1]), Value: v})
	}
	return hw
}

// --- Prozesse ---

// processesScript liest die Zähler aller Prozesse zweimal im Abstand einer Sekunde: die Last ist
// damit die von jetzt, nicht wie bei ps der Durchschnitt seit dem Start.
const processesScript = "# ferrumtix:processes\n" + pathPrefix + `
echo "@@hz"; getconf CLK_TCK 2>/dev/null || echo 100
echo "@@stat1"; cat /proc/uptime; cat /proc/[0-9]*/stat 2>/dev/null
sleep 1
echo "@@stat2"; cat /proc/uptime; cat /proc/[0-9]*/stat 2>/dev/null
echo "@@ps"; ps -ww -eo pid=,user:32=,rss=,etimes=,args= 2>/dev/null || ps -ww -eo pid=,user=,rss=,etimes=,args= 2>/dev/null
true
`

// Process ist ein laufender Prozess. CPU in Prozent eines Kerns, wie bei top.
type Process struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Memory  int64   `json:"memory"`
	AgeSec  int64   `json:"ageSec"`
	Command string  `json:"command"`
}

// Processes ist die Antwort: höchstens maxProcesses nach Last und nach Speicher zusammen.
type Processes struct {
	Total int       `json:"total"`
	Items []Process `json:"items"`
}

const maxProcesses = 60

// cpuTicks liest je Prozess die verbrauchten Takte; der erste Wert ist die Uhr in Sekunden.
func cpuTicks(sec string) (at float64, ticks map[int]int64) {
	ticks = map[int]int64{}
	for i, l := range lines(sec) {
		if i == 0 {
			at, _ = strconv.ParseFloat(strings.Fields(l)[0], 64)
			continue
		}
		// "pid (name) S ...": der Name darf Leerzeichen und Klammern enthalten.
		end := strings.LastIndexByte(l, ')')
		pid, _, ok := strings.Cut(l, " ")
		if !ok || end < 0 {
			continue
		}
		f := strings.Fields(l[end+1:])
		if len(f) < 13 {
			continue
		}
		ticks[int(toInt(pid))] = toInt(f[11]) + toInt(f[12])
	}
	return at, ticks
}

func parseProcesses(out string) Processes {
	sec := sections(out)
	hz := float64(max(1, toInt(sec["hz"])))
	t1, a := cpuTicks(sec["stat1"])
	t2, b := cpuTicks(sec["stat2"])
	span := t2 - t1
	all := []Process{}
	for _, l := range lines(sec["ps"]) {
		f := strings.Fields(l)
		if len(f) < 5 {
			continue
		}
		p := Process{PID: int(toInt(f[0])), User: f[1], Memory: toInt(f[2]) * 1024, AgeSec: toInt(f[3]), Command: strings.Join(f[4:], " ")}
		if len(p.Command) > 300 {
			p.Command = strings.ToValidUTF8(p.Command[:300], "")
		}
		if x, ok := a[p.PID]; ok && span > 0 {
			p.CPU = max(0, float64(b[p.PID]-x)/hz/span*100)
		}
		all = append(all, p)
	}
	res := Processes{Total: len(all), Items: []Process{}}
	byCPU, byMem := slices.Clone(all), slices.Clone(all)
	sort.SliceStable(byCPU, func(i, j int) bool { return byCPU[i].CPU > byCPU[j].CPU })
	sort.SliceStable(byMem, func(i, j int) bool { return byMem[i].Memory > byMem[j].Memory })
	seen := map[int]bool{}
	for _, list := range [][]Process{byCPU, byMem} {
		for _, p := range list[:min(len(list), maxProcesses)] {
			if !seen[p.PID] {
				seen[p.PID] = true
				res.Items = append(res.Items, p)
			}
		}
	}
	return res
}

// --- Dienste ---

// servicesScript fragt bekannte Programme nach ihrer Version (nur diese Liste, stdin zu, 5
// Sekunden) und nennt die laufenden Dienste. v <Anzeigename> <Programm> <Dienste> <Parameter>.
const servicesScript = "# ferrumtix:services\n" + pathPrefix + `
T=; command -v timeout >/dev/null 2>&1 && T="timeout 5"
v() { n=$1; b=$2; u=$3; shift 3; p=$(command -v "$b" 2>/dev/null) || return 0; s=
  if command -v systemctl >/dev/null 2>&1; then for x in $u; do a=$(systemctl is-active "$x" 2>/dev/null </dev/null); case "$a" in active|failed) s=$a; break;; inactive) s=inactive;; esac; done; fi
  echo "$n|$s|$($T "$p" "$@" 2>&1 </dev/null | head -n 4 | tr '\n' ' ')"; }
echo "@@versions"
v Docker docker "docker" --version
v "Docker Compose" docker "" compose version
v Podman podman "podman" --version
v containerd containerd "containerd" --version
v nginx nginx "nginx" -v
v Apache apache2 "apache2" -v
v Apache httpd "httpd" -v
v Caddy caddy "caddy" version
v HAProxy haproxy "haproxy" -v
v Traefik traefik "traefik" version
v PHP php "" -v
for f in /usr/sbin/php-fpm[0-9]* /usr/sbin/php-fpm; do [ -x "$f" ] && { b=${f##*/}; x=${b#php-fpm}; v PHP-FPM "$f" "php$x-fpm php-fpm" -v; }; done
if command -v mariadbd >/dev/null 2>&1; then v MariaDB mariadbd "mariadb mysql" --version
elif command -v mysqld >/dev/null 2>&1; then v MySQL mysqld "mysql mysqld" --version
elif command -v mariadb >/dev/null 2>&1; then v "MariaDB (Client)" mariadb "" --version
elif command -v mysql >/dev/null 2>&1; then v "MySQL (Client)" mysql "" --version; fi
g=0; for f in /usr/lib/postgresql/*/bin/postgres /usr/pgsql-*/bin/postgres; do [ -x "$f" ] && { g=1; v PostgreSQL "$f" "postgresql" --version; }; done
[ $g = 0 ] && { if command -v postgres >/dev/null 2>&1; then v PostgreSQL postgres "postgresql" --version; else v "PostgreSQL (Client)" psql "" --version; fi; }
v Redis redis-server "redis-server redis" --version
v Valkey valkey-server "valkey-server valkey" --version
v MongoDB mongod "mongod" --version
v InfluxDB influxd "influxdb" version
v Grafana grafana-server "grafana-server" -v
v Prometheus prometheus "prometheus" --version
v Node.js node "" --version
v Python python3 "" --version
v Java java "" -version
v Go go "" version
v Ruby ruby "" --version
v Perl perl "" -e 'printf "%vd", $^V'
v OpenSSH sshd "ssh sshd" -V
v OpenSSL openssl "" version
v Samba smbd "smbd smb" --version
v Postfix postconf "postfix" -h mail_version
v Dovecot dovecot "dovecot" --version
v Bind named "named bind9" -v
v Unbound unbound "unbound" -V
v WireGuard wg "" --version
v Tailscale tailscale "tailscaled" version
v OpenVPN openvpn "openvpn" --version
v Fail2ban fail2ban-client "fail2ban" --version
v QEMU qemu-system-x86_64 "" --version
v libvirt libvirtd "libvirtd virtqemud" --version
v Git git "" --version
v BorgBackup borg "" --version
v FFmpeg ffmpeg "" -version
echo "@@units"
{ systemctl list-units --state=failed --no-legend --plain; systemctl list-units --type=service --state=running --no-legend --plain; } 2>/dev/null </dev/null | awk '{u=$1; s=$4; $1=$2=$3=$4=""; sub(/^ +/, ""); print u"|"s"|"$0}'
true
`

// ServiceVersion ist ein bekanntes Programm mit Version; State ist leer, wenn es kein Dienst ist.
type ServiceVersion struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	State   string `json:"state,omitempty"`
}

// Unit ist ein laufender oder fehlgeschlagener Dienst von systemd.
type Unit struct {
	ID          string `json:"id"` // mit Endung
	Name        string `json:"name"`
	State       string `json:"state"`
	Description string `json:"description"`
}

// Services ist das Ergebnis von servicesScript.
type Services struct {
	Versions []ServiceVersion `json:"versions"`
	Units    []Unit           `json:"units"`
}

var versionPattern = regexp.MustCompile(`\d+(?:\.\d+)+[0-9A-Za-z.+~_:-]*`)

// versionIn sucht die Version in der Ausgabe eines Programms.
func versionIn(out string) string {
	return strings.TrimRight(versionPattern.FindString(out), ".:,-_")
}

func parseServices(out string) Services {
	sec := sections(out)
	res := Services{Versions: []ServiceVersion{}, Units: []Unit{}}
	for _, l := range lines(sec["versions"]) {
		f := strings.SplitN(l, "|", 3)
		if len(f) != 3 {
			continue
		}
		ver := versionIn(f[2])
		s := ServiceVersion{Name: f[0], Version: ver, State: f[1]}
		// Ohne Version (Unterbefehl fehlt, Programm nicht ausführbar) nur, wenn es ein Dienst ist.
		if (ver == "" && s.State == "") || slices.Contains(res.Versions, s) {
			continue
		}
		res.Versions = append(res.Versions, s)
	}
	for _, l := range lines(sec["units"]) {
		if f := strings.SplitN(l, "|", 3); len(f) == 3 {
			res.Units = append(res.Units, Unit{ID: f[0], Name: strings.TrimSuffix(f[0], ".service"), State: f[1], Description: f[2]})
		}
	}
	return res
}

// --- Abruf ---

// session ist eine offene Verbindung zu einem Gerät mit dem, was Befehle mit Rechten brauchen.
type session struct {
	h  Host
	c  *ssh.Client
	pw string
	m  *monitor // nil: Close schließt immer
}

// open verbindet sich mit dem Gerät, mit einer offenen Verbindung, wenn gerade eine frei ist.
func (m *monitor) open(ctx context.Context, h Host) (*session, error) {
	if c, pw := m.conns.take(h); c != nil {
		return &session{h: h, c: c, pw: pw, m: m}, nil
	}
	s, err := m.dial(ctx, h)
	if err == nil {
		s.m = m
	}
	return s, err
}

// dial öffnet immer eine eigene Verbindung (Terminal).
func (m *monitor) dial(ctx context.Context, h Host) (*session, error) {
	c, pw, err := connect(ctx, m.core, h)
	if err != nil {
		return nil, err
	}
	return &session{h: h, c: c, pw: pw}, nil
}

// Close gibt die Verbindung zurück. Nur solange jemand zusieht, bleibt sie kurz offen.
func (s *session) Close() {
	if s.m != nil && s.m.live() && s.m.conns.put(s.h, s.c, s.pw) {
		return
	}
	s.c.Close()
}

// script führt ein Skript als der angemeldete Benutzer aus.
func (s *session) script(ctx context.Context, text string) (string, error) {
	return capture(ctx, s.c, "sh -s", text)
}

// root führt einen Befehl mit den Rechten von root aus (siehe sudoWrap).
func (s *session) root(ctx context.Context, cmd string) (string, error) {
	line, stdin := sudoWrap(s.h, s.pw, pathPrefix+cmd)
	return capture(ctx, s.c, line, stdin)
}

const detailTimeout = 60 * time.Second

// details liest einen Bereich eines Geräts.
func (m *monitor) details(ctx context.Context, h Host, part string) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	switch part {
	case "hardware":
		out, err := s.script(ctx, hardwareScript)
		return parseHardware(out), err
	case "processes":
		out, err := s.script(ctx, processesScript)
		return parseProcesses(out), err
	case "services":
		out, err := s.script(ctx, servicesScript)
		return parseServices(out), err
	case "docker":
		if cur, ok := m.hosts.get(h.ID); ok {
			s.h.Projects = cur.Projects // h kann aus der Zeit vor dem Anlegen stammen
		}
		return s.docker(ctx, m.dockerDirect(h))
	case "stats":
		out, err := s.dockerRun(ctx, m.dockerDirect(h), statsCommand)
		return parseStats(out), err
	case "volumes":
		out, err := s.dockerRun(ctx, m.dockerDirect(h), volumesCommand)
		return parseVolumes(out), err
	case "proxmox":
		return s.proxmox(ctx)
	case "nextid":
		return s.nextID(ctx)
	case "dsm":
		return s.dsm(ctx)
	}
	return nil, errBadAction
}
