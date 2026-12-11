package main

import (
	"bufio"
	"strconv"
	"strings"
)

// probeScript läuft per SSH auf dem Gerät (sh, ohne root) und gibt Zeilen "schlüssel=wert" aus.
// Platten: nur lokale Dateisysteme (Netzfreigaben gehören zum NAS), je Gerät nur der erste
// Einhängepunkt (btrfs-Subvolumes und Bind-Mounts zeigen sonst dieselbe Platte mehrfach).
// Nur lesend; Updates werden aus dem Zwischenspeicher der Paketverwaltung gezählt, ohne ihn zu
// erneuern (das tut "Updates suchen" mit sudo).
const probeScript = `LC_ALL=C; export LC_ALL
echo "kernel=$(uname -r)"
echo "arch=$(uname -m)"
echo "hostname=$(hostname 2>/dev/null || cat /etc/hostname)"
if [ -r /etc/os-release ]; then . /etc/os-release; echo "os=${PRETTY_NAME:-$NAME}"; echo "osid=$ID"; echo "oslike=$ID_LIKE"; fi
echo "uptime=$(cut -d' ' -f1 /proc/uptime)"
echo "load=$(cut -d' ' -f1-3 /proc/loadavg)"
echo "cpus=$(nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo)"
awk '/^MemTotal:/{print "memtotal="$2*1024} /^MemAvailable:/{print "memavail="$2*1024} /^SwapTotal:/{print "swaptotal="$2*1024} /^SwapFree:/{print "swapfree="$2*1024}' /proc/meminfo
df -P -l -B1 -x tmpfs -x devtmpfs -x squashfs -x overlay -x efivarfs 2>/dev/null | awk 'NR>1 && $2>0 && !seen[$1]++ {print "disk="$6"|"$2"|"$3"|"$4}'
if command -v apt-get >/dev/null 2>&1; then
  echo "pkg=apt"
  apt-get -s -o Debug::NoLocking=1 upgrade 2>/dev/null | awk '/^Inst /{n++; if ($0 ~ /[Ss]ecurity/) s++} END{print "updates="n+0; print "security="s+0}'
elif command -v zypper >/dev/null 2>&1; then
  echo "pkg=zypper"
  zypper --non-interactive --no-refresh --quiet list-updates 2>/dev/null | awk -F'|' 'NR>2 && $1 ~ /v/ {n++} END{print "updates="n+0}'
  zypper --non-interactive --no-refresh --quiet list-patches --category security 2>/dev/null | awk -F'|' 'NR>2 && $0 ~ /needed/ {s++} END{print "security="s+0}'
elif command -v pacman >/dev/null 2>&1; then
  echo "pkg=pacman"
  if command -v checkupdates >/dev/null 2>&1; then
    echo "updates=$(checkupdates 2>/dev/null | wc -l)"
  else
    echo "updates=$(pacman -Qu 2>/dev/null | wc -l)"
  fi
elif command -v dnf >/dev/null 2>&1; then
  echo "pkg=dnf"
  echo "updates=$(dnf -q -C check-update 2>/dev/null | awk 'NF==3 && $0 !~ /^(Last|Obsoleting)/' | wc -l)"
fi
if [ -f /var/run/reboot-required ] || [ -f /run/reboot-required ]; then echo "reboot=1"
elif command -v zypper >/dev/null 2>&1 && [ -x /usr/bin/zypper ]; then zypper needs-rebooting >/dev/null 2>&1; [ $? -eq 102 ] && echo "reboot=1"
elif [ ! -d "/usr/lib/modules/$(uname -r)" ] && [ ! -d "/lib/modules/$(uname -r)" ]; then echo "reboot=1"
fi
if command -v systemctl >/dev/null 2>&1; then echo "failed=$(systemctl --failed --no-legend --plain 2>/dev/null | awk '{print $1}' | tr '\n' ' ')"; fi
if command -v docker >/dev/null 2>&1; then echo "docker=1"; fi
echo "sudo=$(sudo -n true 2>/dev/null && echo 1 || echo 0)"
`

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
	Pkg       string    `json:"pkg"`
	Updates   int       `json:"updates"`
	Security  int       `json:"security"`
	Reboot    bool      `json:"reboot"`
	Failed    []string  `json:"failed"`
	Docker    bool      `json:"docker"`
	Sudo      bool      `json:"sudo"`
}

// parseProbe liest die Ausgabe von probeScript. Unbekannte oder kaputte Zeilen fallen weg.
func parseProbe(out string) Probe {
	var p Probe
	p.Disks = []Disk{}
	p.Failed = []string{}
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
		case "pkg":
			p.Pkg = v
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
		case "sudo":
			p.Sudo = v == "1"
		}
	}
	return p
}

func hasDisk(list []Disk, mount string) bool {
	for _, d := range list {
		if d.Mount == mount {
			return true
		}
	}
	return false
}

// updateCommands sind die Befehle zum Einspielen der Updates je Paketverwaltung, ohne Rückfragen.
// refresh erneuert nur die Paketlisten ("Updates suchen").
var updateCommands = map[string]struct{ refresh, upgrade string }{
	"apt":    {"apt-get update", "DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confold dist-upgrade"},
	"zypper": {"zypper --non-interactive refresh", "zypper --non-interactive update --auto-agree-with-licenses"},
	// pacman: kein "pacman -Sy" allein (Teil-Updates); checkupdates nutzt eine eigene Datenbank.
	"pacman": {"", "pacman -Syu --noconfirm"},
	"dnf":    {"dnf -y makecache", "dnf -y upgrade"},
}
