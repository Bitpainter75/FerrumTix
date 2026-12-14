package main

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Gesundheit der Datenträger: SMART-Werte der Laufwerke, Zustand der ZFS-Pools, Fehlerzähler von
// BTRFS. Alles nur lesend, aber mit root, deshalb nur, wo das Plugin root werden kann, und selten
// (zusammen mit dem Zählen der Updates). Schlafende Platten weckt die Prüfung nicht.

// Drive ist ein Laufwerk mit seinen SMART-Werten.
type Drive struct {
	Dev    string `json:"dev"`
	Model  string `json:"model,omitempty"`
	Serial string `json:"serial,omitempty"`
	State  string `json:"state"` // ok, warning, error, standby, unknown
	Passed bool   `json:"passed"`
	Temp   int    `json:"temp,omitempty"`
	Hours  int64  `json:"hours,omitempty"`
	// Reallocated, Pending, Uncorrectable: ersetzte, wartende und nicht lesbare Sektoren;
	// MediaErrors: Datenfehler bei NVMe; Wear: verbrauchte Lebensdauer in Prozent (NVMe).
	Reallocated   int64 `json:"reallocated,omitempty"`
	Pending       int64 `json:"pending,omitempty"`
	Uncorrectable int64 `json:"uncorrectable,omitempty"`
	MediaErrors   int64 `json:"mediaErrors,omitempty"`
	Wear          int   `json:"wear,omitempty"`
}

// faults ist die Zahl der Fehler, deren Anstieg einen Hinweis auslöst.
func (d Drive) faults() int64 { return d.Reallocated + d.Pending + d.Uncorrectable + d.MediaErrors }

// Pool ist ein ZFS-Pool oder ein BTRFS-Dateisystem.
type Pool struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // zfs, btrfs
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"` // letzte Prüfung (scrub) bei ZFS
	Errors int64  `json:"errors"`
	OK     bool   `json:"ok"`
}

// Health ist der Zustand der Datenträger eines Geräts.
type Health struct {
	Checked time.Time `json:"checked,omitzero"`
	Drives  []Drive   `json:"drives"`
	Pools   []Pool    `json:"pools"`
	NoSmart bool      `json:"noSmart,omitempty"` // smartctl fehlt auf dem Gerät
}

// level: "" ohne Befund, sonst warning oder error.
func (h *Health) level() string {
	if h == nil {
		return ""
	}
	res := ""
	for _, d := range h.Drives {
		switch d.State {
		case "error":
			return "error"
		case "warning":
			res = "warning"
		}
	}
	for _, p := range h.Pools {
		if !p.OK {
			res = "warning"
		}
	}
	return res
}

const healthCommand = `# ferrumtix:health
if command -v smartctl >/dev/null 2>&1; then
  for b in /sys/block/*; do
    d=${b##*/}
    case $d in loop*|ram*|zram*|zd*|rbd*|nbd*|sr*|fd*|md*|dm-*|synoboot*|mmcblk*boot*) continue;; esac
    [ -e "/dev/$d" ] || continue
    echo "@@smart $d"; smartctl -n standby -i -H -A "/dev/$d" 2>/dev/null </dev/null
  done
else echo "@@nosmart"; fi
if command -v zpool >/dev/null 2>&1; then echo "@@zfs"; zpool status 2>/dev/null; fi
if command -v btrfs >/dev/null 2>&1; then
  awk '$3=="btrfs" && !s[$1]++ {print $2}' /proc/mounts | while read -r m; do m=$(printf '%b' "$m"); echo "@@btrfs $m"; btrfs device stats "$m" 2>/dev/null; done
fi
true`

var (
	reSmartAttr = regexp.MustCompile(`^\s*(\d+)\s+\S+\s+0x[0-9a-f]+\s+\d+\s+\d+\s+\S+\s+\S+\s+\S+\s+\S+\s+(\d+)`)
	reFirstNum  = regexp.MustCompile(`\d[\d,.]*`)
)

// firstNum liest die erste ganze Zahl einer Angabe ("12,345 hours", "38 Celsius", "3%").
func firstNum(s string) int64 {
	n, _ := strconv.ParseInt(strings.NewReplacer(",", "", ".", "").Replace(reFirstNum.FindString(s)), 10, 64)
	return n
}

func parseHealth(out string) Health {
	h := Health{Drives: []Drive{}, Pools: []Pool{}}
	var head, body string
	flush := func() {
		kind, arg, _ := strings.Cut(head, " ")
		switch kind {
		case "nosmart":
			h.NoSmart = true
		case "smart":
			if d, ok := parseSmart(arg, body); ok {
				h.Drives = append(h.Drives, d)
			}
		case "zfs":
			h.Pools = append(h.Pools, parseZpools(body)...)
		case "btrfs":
			p := Pool{Name: arg, Kind: "btrfs", State: "OK", OK: true}
			seen := false
			for _, l := range lines(body) {
				if f := strings.Fields(l); len(f) == 2 && strings.Contains(f[0], "].") {
					seen = true
					p.Errors += toInt(f[1])
				}
			}
			if p.Errors > 0 {
				p.State, p.OK = "ERRORS", false
			}
			if seen {
				h.Pools = append(h.Pools, p)
			}
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if n, ok := strings.CutPrefix(l, "@@"); ok {
			flush()
			head, body = strings.TrimSpace(n), ""
			continue
		}
		body += l + "\n"
	}
	flush()
	return h
}

// parseSmart liest die Ausgabe von smartctl. Laufwerke ohne SMART (virtuelle Platten, manche
// USB-Gehäuse) fallen weg.
func parseSmart(dev, out string) (Drive, bool) {
	d := Drive{Dev: dev, State: "unknown"}
	known := false
	critical := false
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Device is in STANDBY") || strings.Contains(l, "Device is in SLEEP") {
			d.State = "standby"
			return d, true
		}
		if m := reSmartAttr.FindStringSubmatch(l); m != nil {
			raw := toInt(m[2])
			switch m[1] {
			case "5":
				d.Reallocated = raw
			case "9":
				d.Hours = raw
			case "194":
				d.Temp = int(raw)
			case "190":
				if d.Temp == 0 {
					d.Temp = int(raw)
				}
			case "197":
				d.Pending = raw
			case "198":
				d.Uncorrectable = raw
			}
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Device Model", "Model Number", "Product":
			d.Model = v
		case "Serial Number", "Serial number":
			d.Serial = v
		case "SMART overall-health self-assessment test result":
			known, d.Passed = true, v == "PASSED"
		case "SMART Health Status":
			known, d.Passed = true, v == "OK"
		case "Temperature", "Current Drive Temperature":
			d.Temp = int(firstNum(v))
		case "Power On Hours", "Accumulated power on time, hours":
			d.Hours = firstNum(v)
		case "Percentage Used":
			d.Wear = int(firstNum(v))
		case "Media and Data Integrity Errors":
			d.MediaErrors = firstNum(v)
		case "Critical Warning":
			critical = v != "0x00"
		case "Elements in grown defect list":
			d.Reallocated = firstNum(v)
		}
	}
	if d.Temp > 150 {
		d.Temp = 0 // manche Laufwerke packen mehrere Werte in das Feld
	}
	if !known {
		return d, false
	}
	switch {
	case !d.Passed || critical:
		d.State = "error"
	case d.faults() > 0 || d.Wear >= 90:
		d.State = "warning"
	default:
		d.State = "ok"
	}
	return d, true
}

func parseZpools(out string) []Pool {
	res := []Pool{}
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		v = strings.TrimSpace(v)
		if ok && k == "pool" {
			res = append(res, Pool{Name: v, Kind: "zfs", OK: true})
			continue
		}
		if !ok || len(res) == 0 {
			continue
		}
		p := &res[len(res)-1]
		switch k {
		case "state":
			p.State = v
			p.OK = v == "ONLINE"
		case "scan":
			p.Detail = v
		case "errors":
			if v != "No known data errors" {
				p.OK = false
				p.Errors = max(1, firstNum(v))
			}
		}
	}
	return res
}

// checkHealth liest die Gesundheit der Datenträger. Der Aufrufer hält hostLock.
func (m *monitor) checkHealth(ctx context.Context, h Host) error {
	before := m.get(h.ID)
	if !before.Online || !canRoot(h, before) {
		return errNoSudo
	}
	s, err := m.open(ctx, h)
	if err != nil {
		return err
	}
	defer s.Close()
	out, err := s.root(ctx, healthCommand)
	if err != nil {
		if errors.Is(err, errNoSudo) {
			m.setNoSudo(h.ID, true)
		}
		return err
	}
	fresh := parseHealth(out)
	fresh.Checked = m.now()
	m.mu.Lock()
	st, ok := m.status[h.ID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	awake := fresh.awake()
	fresh.keepSleeping(st.Health)
	notes := healthNotes(h, st.Health, fresh)
	st.Health = &fresh
	if !h.alerts().HotOff {
		notes = append(notes, watchTemps(h, &st, awake, fresh.Checked)...)
	}
	m.status[h.ID] = st
	m.saveLocked()
	m.mu.Unlock()
	m.send(ctx, notes)
	return nil
}

// awake sind die Laufwerke, die gerade geantwortet haben.
func (h *Health) awake() []Drive {
	var out []Drive
	for _, d := range h.Drives {
		if d.State != "standby" {
			out = append(out, d)
		}
	}
	return out
}

// keepSleeping übernimmt die letzten Werte von Platten, die gerade schlafen.
func (h *Health) keepSleeping(prev *Health) {
	if prev == nil {
		return
	}
	for i, d := range h.Drives {
		if d.State != "standby" {
			continue
		}
		for _, o := range prev.Drives {
			if o.Dev == d.Dev {
				h.Drives[i] = o
			}
		}
	}
}

// healthNotes meldet neue Befunde: ein Laufwerk, dessen Selbstprüfung jetzt fehlschlägt, mehr
// Fehler als zuvor, Fehler in einem Pool.
func healthNotes(h Host, prev *Health, now Health) []ferrumnix.Note {
	if !h.alerts().Health {
		return nil
	}
	var notes []ferrumnix.Note
	add := func(kind string, vars map[string]string) {
		vars["host"] = h.Name
		notes = append(notes, ferrumnix.Note{Kind: kind, Vars: vars, Link: "hosts/" + h.ID + "/hardware", Admins: true})
	}
	old, oldPool := map[string]Drive{}, map[string]Pool{}
	if prev != nil {
		for _, d := range prev.Drives {
			old[d.Dev+"|"+d.Model] = d
		}
		for _, p := range prev.Pools {
			oldPool[p.Name] = p
		}
	}
	for _, d := range now.Drives {
		o := old[d.Dev+"|"+d.Model]
		name := d.Dev
		if d.Model != "" {
			name += " (" + d.Model + ")"
		}
		switch {
		case d.State == "error" && o.State != "error":
			add("disk_failing", map[string]string{"disk": name})
		case d.faults() > o.faults():
			add("disk_errors", map[string]string{"disk": name, "count": strconv.FormatInt(d.faults(), 10)})
		}
	}
	for _, p := range now.Pools {
		if p.Errors > oldPool[p.Name].Errors {
			add("pool_errors", map[string]string{"pool": p.Name, "count": strconv.FormatInt(p.Errors, 10)})
		}
	}
	return notes
}
