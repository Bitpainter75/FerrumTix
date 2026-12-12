package main

import (
	"encoding/gob"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Verlauf der Messwerte eines Geräts: jede Abfrage (eine je Minute) liefert Werte, gespeichert in
// drei Stufen mit fester Zahl an Abschnitten. Gröbere Stufen halten Mittelwerte, deshalb bleibt die
// Datei eines Geräts klein (einige hundert KB), egal wie lange es läuft.

// Messwerte: "cpu", "mem" und "swap" in Prozent, "load" (1 Minute), "rx" und "tx" in Byte je
// Sekunde, "disk:<einhängepunkt>" in Prozent.
type measures map[string]float64

// historyLevels: Länge eines Abschnitts in Sekunden und wie viele davon bleiben.
var historyLevels = []struct {
	step int64
	keep int
}{{60, 1500}, {900, 3000}, {21600, 1700}} // gut 1 Tag, 1 Monat, 1 Jahr

// historyRanges sind die Zeiträume der Oberfläche: Stufe, Dauer und Abschnitt der Antwort.
var historyRanges = map[string]struct {
	level     int
	span, out int64
}{
	"day":   {0, 86400, 300},
	"week":  {1, 7 * 86400, 1800},
	"month": {1, 30 * 86400, 7200},
	"year":  {2, 365 * 86400, 86400},
}

// maxDiskSeries begrenzt die Platten im Verlauf eines Geräts.
const maxDiskSeries = 12

// column ist ein Messwert über die Zeit: Mittel und Zahl der Messungen je Abschnitt.
type column struct {
	Avg []float32
	N   []uint16
}

type historyLevel struct {
	Times []int64 // Beginn der Abschnitte, aufsteigend
	Cols  map[string]*column
}

type hostHistory struct {
	Levels []historyLevel
	dirty  bool
}

func newHostHistory() *hostHistory {
	h := &hostHistory{}
	for range historyLevels {
		h.Levels = append(h.Levels, historyLevel{Cols: map[string]*column{}})
	}
	return h
}

// valid prüft eine geladene Datei: gleiche Stufen und gleich lange Spalten.
func (h *hostHistory) valid() bool {
	if len(h.Levels) != len(historyLevels) {
		return false
	}
	for i := range h.Levels {
		l := &h.Levels[i]
		if l.Cols == nil {
			l.Cols = map[string]*column{}
		}
		for _, c := range l.Cols {
			if c == nil || len(c.Avg) != len(l.Times) || len(c.N) != len(l.Times) {
				return false
			}
		}
	}
	return true
}

func (h *hostHistory) add(t time.Time, m measures) {
	h.dirty = true
	for i, spec := range historyLevels {
		h.Levels[i].add(t.Unix()/spec.step*spec.step, spec.keep, m)
	}
}

func (l *historyLevel) add(start int64, keep int, m measures) {
	last := len(l.Times) - 1
	if last >= 0 && start < l.Times[last] {
		return // die Uhr ging zurück: nichts vermischen
	}
	if last < 0 || start > l.Times[last] {
		l.Times = append(l.Times, start)
		for _, c := range l.Cols {
			c.Avg, c.N = append(c.Avg, 0), append(c.N, 0)
		}
		last++
	}
	for name, v := range m {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		c := l.Cols[name]
		if c == nil {
			c = &column{Avg: make([]float32, len(l.Times)), N: make([]uint16, len(l.Times))}
			l.Cols[name] = c
		}
		if c.N[last] == math.MaxUint16 {
			continue
		}
		c.N[last]++
		c.Avg[last] += (float32(v) - c.Avg[last]) / float32(c.N[last])
	}
	// Erst mit etwas Überhang kürzen, damit nicht jede Minute alles verschoben wird.
	if cut := len(l.Times) - keep; cut >= 60 {
		l.Times = slices.Clone(l.Times[cut:])
		for name, c := range l.Cols {
			c.Avg, c.N = slices.Clone(c.Avg[cut:]), slices.Clone(c.N[cut:])
			if !slices.ContainsFunc(c.N, func(n uint16) bool { return n > 0 }) {
				delete(l.Cols, name) // etwa eine Platte, die es nicht mehr gibt
			}
		}
	}
}

// HistoryView ist die Antwort für die Oberfläche: gleich lange Reihen in festen Schritten, null wo
// nichts gemessen wurde.
type HistoryView struct {
	From   int64                 `json:"from"`
	Step   int64                 `json:"step"`
	Count  int                   `json:"count"`
	Series map[string][]*float64 `json:"series"`
}

func (h *hostHistory) view(now time.Time, name string) (HistoryView, bool) {
	r, ok := historyRanges[name]
	if !ok {
		return HistoryView{}, false
	}
	end := now.Unix()/r.out*r.out + r.out
	v := HistoryView{From: end - r.span, Step: r.out, Count: int(r.span / r.out), Series: map[string][]*float64{}}
	if h == nil {
		return v, true
	}
	l := h.Levels[r.level]
	for key, c := range l.Cols {
		sum, n := make([]float64, v.Count), make([]float64, v.Count)
		any := false
		for i, t := range l.Times {
			if t < v.From || t >= end || c.N[i] == 0 {
				continue
			}
			j := (t - v.From) / r.out
			sum[j] += float64(c.Avg[i]) * float64(c.N[i])
			n[j] += float64(c.N[i])
			any = true
		}
		if !any {
			continue
		}
		out := make([]*float64, v.Count)
		for i := range out {
			if n[i] > 0 {
				x := math.Round(sum[i]/n[i]*100) / 100
				out[i] = &x
			}
		}
		v.Series[key] = out
	}
	return v, true
}

// historyStore hält die Verläufe aller Geräte, je Gerät eine Datei history/<id>.gob im
// Datenordner. Sie gehören zu den Daten (nicht unter cache/) und damit in die Sicherung.
type historyStore struct {
	dir string
	mu  sync.Mutex
	all map[string]*hostHistory
}

func openHistory(dir string) *historyStore {
	s := &historyStore{dir: filepath.Join(dir, "history"), all: map[string]*hostHistory{}}
	os.MkdirAll(s.dir, 0o700)
	return s
}

func (s *historyStore) file(id string) string { return filepath.Join(s.dir, id+".gob") }

// of liefert den Verlauf eines Geräts und lädt ihn beim ersten Mal. Aufrufer hält s.mu.
func (s *historyStore) of(id string) *hostHistory {
	if h := s.all[id]; h != nil {
		return h
	}
	h := newHostHistory()
	if f, err := os.Open(s.file(id)); err == nil {
		loaded := &hostHistory{}
		if gob.NewDecoder(f).Decode(loaded) == nil && loaded.valid() {
			h = loaded
		}
		f.Close()
	}
	s.all[id] = h
	return h
}

func (s *historyStore) add(id string, t time.Time, m measures) {
	if len(m) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.of(id).add(t, m)
}

func (s *historyStore) view(id string, now time.Time, name string) (HistoryView, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.of(id).view(now, name)
}

func (s *historyStore) forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.all, id)
	os.Remove(s.file(id))
}

// save schreibt geänderte Verläufe (alle zehn Minuten und beim Beenden).
func (s *historyStore) save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var first error
	for id, h := range s.all {
		if !h.dirty {
			continue
		}
		if err := writeGob(s.file(id), h); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		h.dirty = false
	}
	return first
}

func writeGob(path string, v any) error {
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = gob.NewEncoder(f).Encode(v)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path + ".tmp")
		return err
	}
	return os.Rename(path+".tmp", path)
}

// counters sind die Zählerstände einer Abfrage; erst der Unterschied zur vorigen ergibt die
// Auslastung des Prozessors und den Durchsatz des Netzes.
type counters struct {
	at                time.Time
	cpuTotal, cpuIdle int64
	netIf             string
	rx, tx            int64
}

// since rechnet Auslastung (Prozent) und Durchsatz (Byte je Sekunde) gegen den vorigen Stand. Nach
// einem Neustart oder nach einer langen Pause gibt es keine Werte.
func (c counters) since(prev counters) (cpu, rx, tx float64) {
	cpu, rx, tx = math.NaN(), math.NaN(), math.NaN()
	sec := c.at.Sub(prev.at).Seconds()
	if prev.at.IsZero() || sec < 1 || sec > 600 {
		return
	}
	if d := c.cpuTotal - prev.cpuTotal; d > 0 && prev.cpuTotal > 0 && c.cpuIdle >= prev.cpuIdle {
		cpu = min(100, max(0, 100*(1-float64(c.cpuIdle-prev.cpuIdle)/float64(d))))
	}
	if c.netIf != "" && c.netIf == prev.netIf && c.rx >= prev.rx && c.tx >= prev.tx {
		rx, tx = float64(c.rx-prev.rx)/sec, float64(c.tx-prev.tx)/sec
	}
	return
}

// measuresOf sammelt die Messwerte einer Abfrage.
func measuresOf(p *Probe) measures {
	m := measures{}
	if p.CPUPct != nil {
		m["cpu"] = *p.CPUPct
	}
	if p.NetRx != nil && p.NetTx != nil {
		m["rx"], m["tx"] = *p.NetRx, *p.NetTx
	}
	if p.MemTotal > 0 {
		m["mem"] = 100 * float64(p.MemTotal-p.MemAvail) / float64(p.MemTotal)
	}
	if p.SwapTotal > 0 {
		m["swap"] = 100 * float64(p.SwapTotal-p.SwapFree) / float64(p.SwapTotal)
	}
	if len(p.Load) > 0 {
		m["load"] = p.Load[0]
	}
	n := 0
	for _, d := range p.Disks {
		if d.Total > 0 && !strings.HasPrefix(d.Mount, "/boot") && n < maxDiskSeries {
			m["disk:"+d.Mount] = 100 * float64(d.Used) / float64(d.Total)
			n++
		}
	}
	return m
}
