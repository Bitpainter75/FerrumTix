package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Alerts legt fest, was ein Gerät als Hinweis meldet. Schwellen in Prozent, 0 heißt aus.
type Alerts struct {
	Down     bool `json:"down"`
	Disk     int  `json:"disk"`
	CPU      int  `json:"cpu"`
	Memory   int  `json:"memory"`
	Minutes  int  `json:"minutes"` // so lange muss CPU oder Speicher über der Schwelle liegen
	Services bool `json:"services"`
	Health   bool `json:"health"` // Verbünde, Pools und Platten
	Images   bool `json:"images"` // neue Docker-Images
	// ContainersOff: keine Hinweise auf Container. Umgekehrt benannt, damit Geräte, deren Hinweise
	// vor dieser Fassung eingestellt wurden, sie bekommen.
	ContainersOff bool `json:"containersOff,omitempty"`
	// Aus demselben Grund UpdatesOff (neue Updates) und HotOff (heiße Laufwerke). Grenzen in Grad, 0
	// heißt Vorgabe (filled); Drives sind eigene Grenzen einzelner Laufwerke nach Drive.key.
	UpdatesOff bool           `json:"updatesOff,omitempty"`
	HotOff     bool           `json:"hotOff,omitempty"`
	HotHDD     int            `json:"hotHdd,omitempty"`
	HotNVMe    int            `json:"hotNvme,omitempty"`
	HotMinutes int            `json:"hotMinutes,omitempty"`
	Drives     map[string]int `json:"drives,omitempty"`
}

// defaultAlerts gilt, solange am Gerät nichts eingestellt ist.
var defaultAlerts = Alerts{Down: true, Disk: diskWarnPct, Minutes: 15, Services: true, Health: true, Images: true}

func (h Host) alerts() Alerts {
	if h.Alerts == nil {
		return defaultAlerts.filled()
	}
	return h.Alerts.filled()
}

// filled setzt die Vorgaben für Grenzen ein, die ein Gerät noch nicht kennt.
func (a Alerts) filled() Alerts {
	for _, f := range []struct {
		v   *int
		def int
	}{{&a.HotHDD, defaultHotHDD}, {&a.HotNVMe, defaultHotNVMe}, {&a.HotMinutes, defaultHotMinutes}} {
		if *f.v == 0 {
			*f.v = f.def
		}
	}
	return a
}

func (a Alerts) valid() bool {
	a = a.filled()
	for _, v := range []int{a.Disk, a.CPU, a.Memory} {
		if v != 0 && (v < 50 || v > 100) {
			return false
		}
	}
	hot := func(v int) bool { return v >= minHot && v <= maxHot }
	for k, v := range a.Drives {
		if k == "" || len(k) > 120 || !hot(v) {
			return false
		}
	}
	return a.Minutes >= 1 && a.Minutes <= 240 && hot(a.HotHDD) && hot(a.HotNVMe) && a.HotMinutes >= 1 && a.HotMinutes <= 1440 && len(a.Drives) <= maxDriveLimits
}

// downAfter: so viele Abfragen in Folge müssen scheitern, ehe ein Gerät als ausgefallen gilt; ein
// einzelner Aussetzer meldet nichts.
const downAfter = 2

// downFor: und mindestens so lange. Bei geöffneter Seite fragt das Plugin alle 30 Sekunden, da
// wären zwei Fehlschläge zu wenig.
const downFor = 50 * time.Second

// rebootQuiet: so lange nach einem Neustart aus dem Plugin meldet das Gerät keinen Ausfall.
const rebootQuiet = 10 * time.Minute

// evaluate vergleicht den neuen Zustand mit den Schwellen, vermerkt in st, was gemeldet ist, und
// liefert die fälligen Hinweise. Jeder Zustand meldet sich einmal und erst nach seinem Ende wieder.
func evaluate(h Host, st *Status, unreachable bool, now time.Time) []ferrumnix.Note {
	a := h.alerts()
	var notes []ferrumnix.Note
	add := func(kind string, vars ...string) {
		m := map[string]string{"host": h.Name}
		for i := 0; i+1 < len(vars); i += 2 {
			m[vars[i]] = vars[i+1]
		}
		link := "hosts/" + h.ID
		if kind == "service_failed" {
			link += "/services/units"
		}
		notes = append(notes, ferrumnix.Note{Kind: kind, Vars: m, Link: link, Admins: true})
	}
	if !st.Online {
		// Ein Gerät, das noch nie erreichbar war, ist falsch eingerichtet, nicht ausgefallen.
		if unreachable && !st.LastOnline.IsZero() {
			if st.Fails++; st.Fails == 1 {
				st.FailSince = now
			}
			if a.Down && st.Fails >= downAfter && now.Sub(st.FailSince) >= downFor && !st.NotifiedDown && !now.Before(st.QuietUntil) && st.Off.IsZero() {
				st.NotifiedDown = true
				add("host_down")
			}
		}
		st.HighSince = nil
		return notes
	}
	// Kurz nach dem Befehl antwortet das Gerät oft noch; erst nach einer Lücke ist es wieder an. Geht
	// es gar nicht aus, gilt es nach einer Weile wieder als eingeschaltet.
	if st.Fails > 0 || now.Sub(st.Off) > rebootQuiet {
		st.Off = time.Time{}
	}
	st.Fails = 0
	if st.NotifiedDown {
		st.NotifiedDown = false
		add("host_up")
	}
	p := st.Probe
	if p == nil {
		return notes
	}

	var full []string
	for _, d := range p.Disks {
		if a.Disk > 0 && d.UsedPct() >= a.Disk {
			full = append(full, d.Mount)
			if !contains(st.NotifiedFull, d.Mount) {
				add("disk_full", "mount", d.Mount, "pct", strconv.Itoa(d.UsedPct()))
			}
		}
	}
	st.NotifiedFull = full

	var broken []string
	for _, r := range p.Raids {
		if !r.OK {
			broken = append(broken, r.Name)
			if a.Health && !contains(st.NotifiedRaid, r.Name) {
				add("raid_degraded", "name", r.Name, "state", r.State)
			}
		}
	}
	st.NotifiedRaid = broken

	// Neu fehlgeschlagene Dienste zusammen in einem Hinweis.
	var fresh []string
	for _, u := range p.Failed {
		if !contains(st.NotifiedFailed, u) {
			fresh = append(fresh, u)
		}
	}
	if a.Services && len(fresh) > 0 {
		more := ""
		if len(fresh) > 5 {
			more = fmt.Sprintf(" +%d", len(fresh)-5)
			fresh = fresh[:5]
		}
		add("service_failed", "units", strings.Join(fresh, ", ")+more)
	}
	st.NotifiedFailed = slices.Clone(p.Failed)

	// Eine neue Map, weil andere die bisherige gerade lesen können.
	if st.HighSince = maps.Clone(st.HighSince); st.HighSince == nil {
		st.HighSince = map[string]time.Time{}
	}
	high := func(name, kind string, pct float64, known bool, limit int) {
		if limit == 0 || !known || pct < float64(limit) {
			if known || limit == 0 {
				delete(st.HighSince, name)
				st.NotifiedHigh = without(st.NotifiedHigh, name)
			}
			return
		}
		since, ok := st.HighSince[name]
		if !ok {
			since = now
			st.HighSince[name] = now
		}
		if now.Sub(since) >= time.Duration(a.Minutes)*time.Minute && !contains(st.NotifiedHigh, name) {
			st.NotifiedHigh = append(slices.Clone(st.NotifiedHigh), name)
			add(kind, "pct", strconv.Itoa(int(pct)), "minutes", strconv.Itoa(a.Minutes))
		}
	}
	cpu := 0.0
	if p.CPUPct != nil {
		cpu = *p.CPUPct
	}
	high("cpu", "cpu_high", cpu, p.CPUPct != nil, a.CPU)
	mem := 0.0
	if p.MemTotal > 0 {
		mem = 100 * float64(p.MemTotal-p.MemAvail) / float64(p.MemTotal)
	}
	high("memory", "memory_high", mem, p.MemTotal > 0, a.Memory)
	return notes
}

func without(list []string, s string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(x string) bool { return x == s })
}

// turnedOff vermerkt, dass das Gerät hier heruntergefahren wurde.
func (m *monitor) turnedOff(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.Off, st.Fails = m.now(), 0
		m.status[id] = st
		m.saveLocked()
	}
}

// quiet unterdrückt den Hinweis auf einen Ausfall für eine Weile (Neustart aus dem Plugin).
func (m *monitor) quiet(id string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.QuietUntil = m.now().Add(d)
		m.status[id] = st
		m.saveLocked()
	}
}
