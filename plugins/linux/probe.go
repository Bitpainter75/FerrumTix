package main

import (
	"bufio"
	"slices"
	"strconv"
	"strings"
)

// pathPrefix: Programme, die nicht im PATH einer SSH-Sitzung ohne Anmelde-Shell stehen (sbin,
// Synology DSM), werden trotzdem gefunden.
const pathPrefix = "PATH=$PATH:/usr/local/bin:/usr/sbin:/sbin:/usr/syno/bin:/usr/syno/sbin; export PATH; LC_ALL=C; export LC_ALL\n"

// statusScript läuft jede Minute per SSH auf dem Gerät (sh, ohne root, nur lesend) und gibt
// Zeilen "schlüssel=wert" aus. Es ist absichtlich billig: Updates zählt updatesScript seltener.
// Große Zahlen immer mit printf: mawk (Debian) schreibt sie sonst als 5.0164e+10.
// Platten: nur lokale Dateisysteme (Netzfreigaben gehören zum NAS), je Gerät nur der erste
// Einhängepunkt (btrfs-Subvolumes und Bind-Mounts zeigen sonst dieselbe Platte mehrfach).
// "Neustart nötig" über fehlende Kernel-Module nur bei pacman und nie in Containern: in einem LXC
// fehlen die Module des Wirts immer. md0 und md1 von DSM (System, Auslagerung) sind für alle
// Einschübe angelegt und zeigen leere Plätze als fehlend; sie zählen nicht.
const statusScript = "# ferrumtix:status\n" + pathPrefix + `
echo "kernel=$(uname -r)"
echo "arch=$(uname -m)"
echo "hostname=$(hostname 2>/dev/null || cat /etc/hostname)"
if [ -r /etc.defaults/VERSION ] && [ -d /usr/syno ]; then
  (. /etc.defaults/VERSION; f=; [ "${smallfixnumber:-0}" != 0 ] && f=" Update $smallfixnumber"; echo "dsm=$productversion-$buildnumber$f"; echo "os=Synology DSM $productversion-$buildnumber$f"); echo "osid=dsm"
elif [ -r /etc/os-release ]; then (. /etc/os-release; echo "os=${PRETTY_NAME:-$NAME}"; echo "osid=$ID"); fi
if command -v pveversion >/dev/null 2>&1; then echo "pve=$(pveversion 2>/dev/null | cut -d/ -f2)"; fi
echo "uptime=$(cut -d' ' -f1 /proc/uptime)"
echo "load=$(cut -d' ' -f1-3 /proc/loadavg)"
awk '/^cpu /{for (i=2; i<=9; i++) t+=$i; printf "cpustat=%.0f|%.0f\n", t, $5+$6}' /proc/stat
i=$(awk '$2=="00000000" {print $1; exit}' /proc/net/route 2>/dev/null)
for b in /sys/class/net/${i:-none}/brif/*; do b=${b##*/}; if [ -e "/sys/class/net/$b/device" ]; then i=$b; break; fi; done
[ -n "$i" ] && awk -v i="$i" '{sub(/^ +/, ""); n=index($0, ":"); if (n>0 && substr($0, 1, n-1)==i) {split(substr($0, n+1), f, " "); printf "net=%s|%.0f|%.0f\n", i, f[1], f[9]}}' /proc/net/dev
echo "cpus=$(nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo)"
awk '/^MemTotal:/{printf "memtotal=%.0f\n", $2*1024} /^MemAvailable:/{printf "memavail=%.0f\n", $2*1024} /^SwapTotal:/{printf "swaptotal=%.0f\n", $2*1024} /^SwapFree:/{printf "swapfree=%.0f\n", $2*1024}' /proc/meminfo
d=$(df -P -l -B1 -x tmpfs -x devtmpfs -x squashfs -x overlay -x efivarfs 2>/dev/null); f=1
if [ -z "$d" ]; then d=$(df -P -k 2>/dev/null | awk 'NR==1 || /^\/dev\//'); f=1024; fi
echo "$d" | awk -v f=$f 'NR>1 && $2>0 && !seen[$1]++ {printf "disk=%s|%.0f|%.0f|%.0f\n", $6, $2*f, $3*f, $4*f}'
if [ -r /proc/mdstat ]; then awk -v syno=$([ -d /usr/syno ] && echo 1 || echo 0) '/^md/{n=$1; l=$4; if (syno && (n=="md0" || n=="md1")) n=""} /blocks/ && n!="" {if (match($0, /\[[U_]+\]/)) print "raid=" n "|" l "|" substr($0, RSTART+1, RLENGTH-2); n=""}' /proc/mdstat; fi
if command -v zpool >/dev/null 2>&1; then zpool list -H -p -o name,size,alloc,health 2>/dev/null | awk '{print "zpool="$1"|"$2"|"$3"|"$4}'; fi
if [ -d /usr/syno ]; then echo "pkg=dsm"
elif command -v apt-get >/dev/null 2>&1; then echo "pkg=apt"
elif command -v zypper >/dev/null 2>&1; then echo "pkg=zypper"
elif command -v pacman >/dev/null 2>&1; then echo "pkg=pacman"
elif command -v dnf >/dev/null 2>&1; then echo "pkg=dnf"; fi
if [ -f /var/run/reboot-required ] || [ -f /run/reboot-required ] || [ -f /run/reboot-needed ]; then echo "reboot=1"
elif command -v pacman >/dev/null 2>&1 && ! systemd-detect-virt -cq 2>/dev/null && [ ! -d "/usr/lib/modules/$(uname -r)" ]; then echo "reboot=1"
fi
if command -v systemctl >/dev/null 2>&1; then echo "failed=$(systemctl --failed --no-legend --plain 2>/dev/null | awk '{print $1}' | tr '\n' ' ')"; fi
if command -v docker >/dev/null 2>&1; then echo "docker=1"; if [ -w /var/run/docker.sock ]; then echo "dockersock=1"; ` + containerStatesScript + `; fi; fi
true
`

// updatesScript zählt die offenen Updates aus dem Zwischenspeicher der Paketverwaltung (ohne
// root, ohne ihn zu erneuern) und prüft, ob sudo ohne Kennwort geht. Läuft seltener als
// statusScript: es rechnet länger, checkupdates fragt die Spiegelserver, und ein vergeblicher
// Versuch mit sudo steht jedes Mal im Protokoll des Geräts.
const updatesScript = "# ferrumtix:updates\n" + pathPrefix + `
if [ -d /usr/syno ]; then :
elif command -v apt-get >/dev/null 2>&1; then
  apt-get -s -o Debug::NoLocking=1 dist-upgrade 2>/dev/null </dev/null | awk '/^Inst /{n++; if ($0 ~ /[Ss]ecurity/) s++} END{print "updates="n+0; print "security="s+0}'
  echo "removable=$(apt-get -s -o Debug::NoLocking=1 autoremove 2>/dev/null </dev/null | awk '/^Remv /{print $2}' | tr '\n' ' ')"
elif command -v zypper >/dev/null 2>&1; then
  zypper --non-interactive --no-refresh --quiet list-updates 2>/dev/null </dev/null | awk -F'|' 'NR>2 && $1 ~ /v/ {n++} END{print "updates="n+0}'
  zypper --non-interactive --no-refresh --quiet list-patches --category security 2>/dev/null </dev/null | awk -F'|' 'NR>2 && $0 ~ /needed/ {s++} END{print "security="s+0}'
elif command -v pacman >/dev/null 2>&1; then
  if command -v checkupdates >/dev/null 2>&1; then echo "updates=$(checkupdates 2>/dev/null </dev/null | wc -l)"
  else echo "updates=$(pacman -Qu 2>/dev/null | wc -l)"; fi
elif command -v dnf >/dev/null 2>&1; then
  echo "updates=$(dnf -q -C check-update 2>/dev/null </dev/null | awk 'NF==3 && $0 !~ /^(Last|Obsoleting)/' | wc -l)"
fi
echo "sudo=$(sudo -n true 2>/dev/null </dev/null && echo 1 || echo 0)"
`

// Raid ist ein Verbund (md oder ZFS-Pool). OK ist falsch, wenn eine Platte fehlt.
type Raid struct {
	Name  string `json:"name"`
	Level string `json:"level"`
	State string `json:"state"`
	OK    bool   `json:"ok"`
	Total int64  `json:"total,omitempty"`
	Used  int64  `json:"used,omitempty"`
}

// Disk ist ein eingehängtes Dateisystem.
type Disk struct {
	Mount string `json:"mount"`
	Total int64  `json:"total"`
	Used  int64  `json:"used"`
	Free  int64  `json:"free"`
}

// UsedPct ist die Belegung in Prozent.
func (d Disk) UsedPct() int {
	if d.Total <= 0 {
		return 0
	}
	return int(d.Used * 100 / d.Total)
}

// Probe ist das Ergebnis einer Abfrage.
type Probe struct {
	Hostname  string    `json:"hostname"`
	OS        string    `json:"os"`
	OSID      string    `json:"osId"`
	Kernel    string    `json:"kernel"`
	Arch      string    `json:"arch"`
	UptimeSec int64     `json:"uptimeSec"`
	Load      []float64 `json:"load"`
	CPUs      int       `json:"cpus"`
	MemTotal  int64     `json:"memTotal"`
	MemAvail  int64     `json:"memAvail"`
	SwapTotal int64     `json:"swapTotal"`
	SwapFree  int64     `json:"swapFree"`
	Disks     []Disk    `json:"disks"`
	Raids     []Raid    `json:"raids"`
	Pkg       string    `json:"pkg"`
	Reboot    bool      `json:"reboot"`
	Failed    []string  `json:"failed"`
	Docker    bool      `json:"docker"`
	PVE       string    `json:"pve,omitempty"` // Version von Proxmox VE
	DSM       string    `json:"dsm,omitempty"` // Version von Synology DSM
	// DockerSock: der Benutzer darf selbst an Docker, ohne sudo.
	DockerSock bool `json:"dockerSock,omitempty"`
	// Aus der selteneren Prüfung (updatesScript) bzw. mit sudo geholt, von jeder Abfrage
	// übernommen (keepSlow).
	Updates     int      `json:"updates"`
	Security    int      `json:"security"`
	Removable   []string `json:"removable,omitempty"` // nicht mehr benötigte Pakete (apt)
	DSMUpdate   string   `json:"dsmUpdate,omitempty"` // Meldung von DSM über eine neue Fassung
	Sudo        bool     `json:"sudo"`
	GuestsUp    int      `json:"guestsUp,omitempty"`
	GuestsTotal int      `json:"guestsTotal,omitempty"`
	// Gegen die vorige Abfrage gerechnet: Auslastung des Prozessors in Prozent, Durchsatz der
	// Schnittstelle mit der Standardroute (bei einer Bridge ihr Netzwerkanschluss) in Byte je Sekunde. Fehlen nach einem Neustart.
	CPUPct      *float64 `json:"cpuPct,omitempty"`
	NetIf       string   `json:"netIf,omitempty"`
	NetRx       *float64 `json:"netRx,omitempty"`
	NetTx       *float64 `json:"netTx,omitempty"`
	raw         counters
	guestsAsked bool // diese Abfrage hat nach den Gästen gefragt
	// Container: ihre Zahl, und in dieser Abfrage ihr Zustand (containers.go).
	ContainersUp    int `json:"containersUp,omitempty"`
	ContainersTotal int `json:"containersTotal,omitempty"`
	// OwnProjects sind die Projekte, in denen FerrumNix oder dieses Plugin laufen.
	OwnProjects     []string `json:"ownProjects,omitempty"`
	containers      []containerProbe
	containersAsked bool
	sudoDocker      bool // mit sudo gefragt
}

// keepSlow übernimmt aus der vorigen Abfrage, was nur die selteneren Prüfungen liefern.
func (p *Probe) keepSlow(prev *Probe) {
	if prev == nil {
		return
	}
	p.Updates, p.Security, p.Removable, p.DSMUpdate, p.Sudo = prev.Updates, prev.Security, prev.Removable, prev.DSMUpdate, prev.Sudo
	p.GuestsUp, p.GuestsTotal = prev.GuestsUp, prev.GuestsTotal
	if !p.containersAsked && p.Docker {
		p.ContainersUp, p.ContainersTotal, p.OwnProjects = prev.ContainersUp, prev.ContainersTotal, prev.OwnProjects
	}
}

// parseProbe liest die Ausgabe von statusScript. Unbekannte oder kaputte Zeilen fallen weg.
func parseProbe(out string) Probe {
	p := Probe{Disks: []Disk{}, Failed: []string{}, Raids: []Raid{}}
	parseInto(&p, out)
	return p
}

// parseInto liest Zeilen "schlüssel=wert" in p.
func parseInto(p *Probe, out string) {
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	num := func(s string) int64 {
		n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return n
	}
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "hostname":
			p.Hostname = v
		case "os":
			p.OS = v
		case "osid":
			p.OSID = v
		case "kernel":
			p.Kernel = v
		case "arch":
			p.Arch = v
		case "uptime":
			f, _ := strconv.ParseFloat(strings.Fields(v + " 0")[0], 64)
			p.UptimeSec = int64(f)
		case "load":
			for _, f := range strings.Fields(v) {
				x, err := strconv.ParseFloat(f, 64)
				if err == nil {
					p.Load = append(p.Load, x)
				}
			}
		case "cpustat":
			if f := strings.Split(v, "|"); len(f) == 2 {
				p.raw.cpuTotal, p.raw.cpuIdle = num(f[0]), num(f[1])
			}
		case "net":
			if f := strings.Split(v, "|"); len(f) == 3 {
				p.NetIf, p.raw.netIf, p.raw.rx, p.raw.tx = f[0], f[0], num(f[1]), num(f[2])
			}
		case "cpus":
			p.CPUs = int(num(v))
		case "memtotal":
			p.MemTotal = num(v)
		case "memavail":
			p.MemAvail = num(v)
		case "swaptotal":
			p.SwapTotal = num(v)
		case "swapfree":
			p.SwapFree = num(v)
		case "disk":
			f := strings.Split(v, "|")
			if len(f) == 4 {
				d := Disk{Mount: f[0], Total: num(f[1]), Used: num(f[2]), Free: num(f[3])}
				if d.Total > 0 && !hasDisk(p.Disks, d.Mount) {
					p.Disks = append(p.Disks, d)
				}
			}
		case "raid":
			if f := strings.Split(v, "|"); len(f) == 3 {
				p.Raids = append(p.Raids, Raid{Name: f[0], Level: f[1], State: f[2], OK: !strings.Contains(f[2], "_")})
			}
		case "zpool":
			if f := strings.Split(v, "|"); len(f) == 4 {
				p.Raids = append(p.Raids, Raid{Name: f[0], Level: "zfs", State: f[3], OK: f[3] == "ONLINE", Total: num(f[1]), Used: num(f[2])})
			}
		case "pve":
			p.PVE = v
		case "dsm":
			p.DSM = v
		case "pkg":
			p.Pkg = v
		case "removable":
			p.Removable = strings.Fields(v)
		case "updates":
			p.Updates = int(num(v))
		case "security":
			p.Security = int(num(v))
		case "reboot":
			p.Reboot = v == "1"
		case "failed":
			for _, u := range strings.Fields(v) {
				if strings.Contains(u, ".") {
					p.Failed = append(p.Failed, u)
				}
			}
		case "docker":
			p.Docker = v == "1"
		case "dockersock":
			p.DockerSock = v == "1"
		case "ctok":
			p.containersAsked = true
		case "ct":
			if c, ok := parseContainerProbe(v); ok {
				p.containers = append(p.containers, c)
				p.ContainersTotal++
				if c.State == "running" {
					p.ContainersUp++
				}
				if c.Project != "" && ownImage(c.Image) && !slices.Contains(p.OwnProjects, c.Project) {
					p.OwnProjects = append(p.OwnProjects, c.Project)
				}
			}
		case "sudo":
			p.Sudo = v == "1"
		}
	}
}

func hasDisk(list []Disk, mount string) bool {
	for _, d := range list {
		if d.Mount == mount {
			return true
		}
	}
	return false
}
