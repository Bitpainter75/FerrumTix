package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// diskWarnPct: ab dieser Belegung gilt eine Platte als fast voll (Hinweis, Warnung in der Kachel).
const diskWarnPct = 90

// Status ist der letzte bekannte Zustand eines Geräts.
type Status struct {
	Online     bool      `json:"online"`
	Checked    time.Time `json:"checked,omitzero"`
	LastOnline time.Time `json:"lastOnline,omitzero"`
	Error      string    `json:"error,omitempty"`
	Probe      *Probe    `json:"probe,omitempty"`
	// UpdatesChecked: letzte Zählung der Updates; UpdatesTried auch ein vergeblicher Versuch.
	UpdatesChecked time.Time `json:"updatesChecked,omitzero"`
	UpdatesTried   time.Time `json:"updatesTried,omitzero"`
	GuestsTried    time.Time `json:"guestsTried,omitzero"`
	// NoSudo: sudo hat das Kennwort abgelehnt. Dann versucht es das Plugin nicht mehr von selbst,
	// sonst stünde alle paar Stunden ein Fehlversuch im Protokoll des Geräts.
	NoSudo bool `json:"noSudo,omitempty"`
	// Gemeldet: was schon als Hinweis ging, damit er nicht bei jeder Prüfung wiederkommt.
	NotifiedDown bool     `json:"notifiedDown,omitempty"`
	NotifiedFull []string `json:"notifiedFull,omitempty"`
	NotifiedRaid []string `json:"notifiedRaid,omitempty"`
}

// level fasst den Zustand für Kachel und Liste zusammen: ok, warning, error, unknown.
func (s Status) level() string {
	switch {
	case s.Checked.IsZero():
		return "unknown"
	case !s.Online:
		return "error"
	}
	p := s.Probe
	if p == nil {
		return "unknown"
	}
	for _, r := range p.Raids {
		if !r.OK {
			return "error"
		}
	}
	if p.Reboot || len(p.Failed) > 0 || p.Security > 0 {
		return "warning"
	}
	for _, d := range p.Disks {
		if d.UsedPct() >= diskWarnPct {
			return "warning"
		}
	}
	return "ok"
}

// notifier und tiles sind die Teile des Kerns, die der Monitor braucht (im Test ersetzt).
type coreAPI interface {
	secretSource
	Notify(ctx context.Context, n ferrumnix.Note) error
	SetTile(ctx context.Context, tile string, data any) error
	DeleteTile(ctx context.Context, tile string) error
}

// monitor prüft die Geräte und hält ihren Zustand (cache/status.json im Datenordner).
type monitor struct {
	hosts *hostStore
	core  coreAPI
	log   *slog.Logger
	path  string
	now   func() time.Time

	mu     sync.Mutex
	status map[string]Status
	runs   map[string]*actionRun
	order  []string
	locks  map[string]*sync.Mutex
}

// Abstände der selteneren Prüfungen; die Abfrage selbst läuft jede Minute (Job "refresh").
const (
	updatesEvery = 6 * time.Hour
	updatesRetry = time.Hour // nach einem Versuch ohne Ergebnis
	guestsEvery  = 5 * time.Minute
)

func newMonitor(dir string, hosts *hostStore, core coreAPI, log *slog.Logger) *monitor {
	// Der Zustand ist Zwischenspeicher: er liegt unter cache/, das die Sicherung von FerrumNix
	// auslässt, wenn der Datenordner unter <data>/plugins/<id> liegt. Eine frühere status.json im
	// Datenordner selbst wird einmal übernommen.
	cache := filepath.Join(dir, "cache")
	os.MkdirAll(cache, 0o700)
	m := &monitor{hosts: hosts, core: core, log: log, path: filepath.Join(cache, "status.json"), now: time.Now,
		status: map[string]Status{}, runs: map[string]*actionRun{}, locks: map[string]*sync.Mutex{}}
	if b, err := os.ReadFile(m.path); err == nil {
		json.Unmarshal(b, &m.status)
	} else if b, err := os.ReadFile(filepath.Join(dir, "status.json")); err == nil {
		json.Unmarshal(b, &m.status)
		if os.WriteFile(m.path, b, 0o600) == nil {
			os.Remove(filepath.Join(dir, "status.json"))
		}
	}
	return m
}

func (m *monitor) get(id string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status[id]
}

// hostLock ist die Sperre eines Geräts für alles, was die Paketverwaltung benutzt.
func (m *monitor) hostLock(id string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.locks[id]
	if l == nil {
		l = &sync.Mutex{}
		m.locks[id] = l
	}
	return l
}

func (m *monitor) setNoSudo(id string, v bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.NoSudo = v
		m.status[id] = st
		m.saveLocked()
	}
}

// resetSlow lässt die selteneren Prüfungen eines Geräts beim nächsten Mal laufen (nach einer
// Änderung von Adresse, Benutzer oder Zugang).
func (m *monitor) resetSlow(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.NoSudo, st.UpdatesTried, st.GuestsTried = false, time.Time{}, time.Time{}
		m.status[id] = st
		m.saveLocked()
	}
}

func (m *monitor) forget(id string) {
	m.mu.Lock()
	delete(m.status, id)
	m.saveLocked()
	m.mu.Unlock()
}

func (m *monitor) saveLocked() {
	b, err := json.Marshal(m.status)
	if err != nil {
		return
	}
	tmp := m.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, m.path)
	}
}

// check fragt ein Gerät ab und vermerkt das Ergebnis; Hinweise bei Wechseln. guests holt die
// Zahl der Gäste auf Proxmox auch dann neu, wenn sie noch nicht fällig ist.
func (m *monitor) check(ctx context.Context, h Host, guests bool) Status {
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	before := m.get(h.ID)
	probe, err := m.probe(ctx, h, before, guests || m.now().Sub(before.GuestsTried) >= guestsEvery)
	now := m.now()
	m.mu.Lock()
	prev := m.status[h.ID]
	st := prev
	st.Checked = now
	if err != nil {
		st.Online = false
		st.Error = errCode(err)
	} else {
		up, total, asked := probe.GuestsUp, probe.GuestsTotal, probe.guestsAsked
		probe.keepSlow(prev.Probe)
		if asked {
			probe.GuestsUp, probe.GuestsTotal = up, total
			st.GuestsTried = now
		}
		st.Online, st.Error, st.Probe, st.LastOnline = true, "", &probe, now
	}
	var notes []ferrumnix.Note
	link := "hosts/" + h.ID
	switch {
	case !st.Online && prev.Online && !st.NotifiedDown && isUnreachable(err):
		st.NotifiedDown = true
		notes = append(notes, ferrumnix.Note{Kind: "host_down", Vars: map[string]string{"host": h.Name}, Link: link, Admins: true})
	case st.Online && st.NotifiedDown:
		st.NotifiedDown = false
		notes = append(notes, ferrumnix.Note{Kind: "host_up", Vars: map[string]string{"host": h.Name}, Link: link, Admins: true})
	}
	if st.Online {
		var full []string
		for _, d := range probe.Disks {
			if d.UsedPct() >= diskWarnPct {
				full = append(full, d.Mount)
				if !contains(prev.NotifiedFull, d.Mount) {
					notes = append(notes, ferrumnix.Note{Kind: "disk_full", Vars: map[string]string{"host": h.Name, "mount": d.Mount, "pct": strconv.Itoa(d.UsedPct())}, Link: link, Admins: true})
				}
			}
		}
		st.NotifiedFull = full
		var broken []string
		for _, r := range probe.Raids {
			if !r.OK {
				broken = append(broken, r.Name)
				if !contains(prev.NotifiedRaid, r.Name) {
					notes = append(notes, ferrumnix.Note{Kind: "raid_degraded", Vars: map[string]string{"host": h.Name, "name": r.Name, "state": r.State}, Link: link, Admins: true})
				}
			}
		}
		st.NotifiedRaid = broken
	}
	// Während der Abfrage entfernt: nicht wieder anlegen.
	if _, known := m.hosts.get(h.ID); known {
		m.status[h.ID] = st
		m.saveLocked()
	}
	m.mu.Unlock()
	for _, n := range notes {
		if err := m.core.Notify(ctx, n); err != nil {
			m.log.Warn("notify failed", "kind", n.Kind, "error", err)
		}
	}
	return st
}

// isUnreachable: nur echte Ausfälle melden, keine fehlenden Zugänge oder Fehler der Einrichtung.
func isUnreachable(err error) bool { return errors.Is(err, errConnect) }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func errCode(err error) string {
	for _, e := range []error{errNoCredential, errHostKeyChanged, errHostKeyMissing, errAuthFailed, errConnect, errNoSudo, errBadAction} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "probe_failed"
}

// probe liest den Zustand eines Geräts; auf Proxmox mit guests auch die Zahl der Gäste, sofern
// das Plugin dort root werden kann.
func (m *monitor) probe(ctx context.Context, h Host, before Status, guests bool) (Probe, error) {
	s, err := m.open(ctx, h)
	if err != nil {
		return Probe{}, err
	}
	defer s.Close()
	out, err := s.script(ctx, statusScript)
	if err != nil {
		return Probe{}, err
	}
	p := parseProbe(out)
	if p.PVE != "" && guests && canRoot(h, before) {
		p.guestsAsked = true
		if out, err := s.root(ctx, "pvesh get /cluster/resources --type vm --output-format json"); err == nil {
			for _, g := range parseGuests(out, strings.SplitN(p.Hostname, ".", 2)[0]) {
				if g.Template {
					continue
				}
				p.GuestsTotal++
				if g.Status == "running" {
					p.GuestsUp++
				}
			}
		}
	}
	return p, nil
}

// canRoot: das Plugin kann auf dem Gerät voraussichtlich root werden, ohne einen Fehlversuch im
// Protokoll zu hinterlassen: als root angemeldet, sudo ohne Kennwort (laut letzter Prüfung) oder
// mit dem gespeicherten Kennwort, solange es nicht abgelehnt wurde.
func canRoot(h Host, st Status) bool {
	return h.User == "root" || (h.Auth == "password" && !st.NoSudo) || (st.Probe != nil && st.Probe.Sudo)
}

// maybeCountUpdates sucht im Hintergrund nach Updates, wenn es fällig ist und auf dem Gerät
// gerade nichts läuft.
func (m *monitor) maybeCountUpdates(h Host) {
	st := m.get(h.ID)
	wait := updatesEvery
	if st.UpdatesTried.After(st.UpdatesChecked) {
		wait = updatesRetry
	}
	if !st.Online || m.now().Sub(st.UpdatesTried) < wait {
		return
	}
	lock := m.hostLock(h.ID)
	if !lock.TryLock() {
		return
	}
	go func() {
		defer lock.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		m.countUpdates(ctx, h, true)
		if err := m.publishTile(ctx, h); err != nil {
			m.log.Warn("tile not delivered", "error", err)
		}
	}()
}

// countUpdates zählt die Updates eines Geräts; mit refresh erneuert es vorher die Paketlisten, wo
// das Plugin root werden kann. Der Aufrufer hält hostLock.
func (m *monitor) countUpdates(ctx context.Context, h Host, refresh bool) error {
	before := m.get(h.ID)
	fresh := Probe{}
	noSudo := before.NoSudo
	err := func() error {
		s, err := m.open(ctx, h)
		if err != nil {
			return err
		}
		defer s.Close()
		pkg := ""
		if before.Probe != nil {
			pkg = before.Probe.Pkg
		}
		if cmd := updateCommands[pkg].refresh; cmd != "" && refresh && canRoot(h, before) {
			if _, err := s.root(ctx, cmd); errors.Is(err, errNoSudo) {
				noSudo = true
			} else if err != nil {
				// Eine Paketquelle antwortet nicht: gezählt wird trotzdem, aus den alten Listen.
				m.log.Info("package lists not refreshed", "host", h.ID, "error", err)
			}
		}
		out, err := s.script(ctx, updatesScript)
		if err != nil {
			return err
		}
		parseInto(&fresh, out)
		if pkg == "dsm" && canRoot(h, before) && !noSudo {
			out, err := s.root(ctx, dsmRootCommand)
			if errors.Is(err, errNoSudo) {
				noSudo = true
			} else if err == nil {
				sec := sections(out)
				fresh.Updates, fresh.DSMUpdate = len(dsmUpdates(sec["updates"])), dsmNewVersion(sec["dsm"])
			}
		}
		return nil
	}()
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.status[h.ID]
	if !ok {
		return err
	}
	st.UpdatesTried, st.NoSudo = m.now(), noSudo
	if err == nil && st.Probe != nil {
		// Eine neue Probe, weil andere die bisherige gerade lesen können.
		p := *st.Probe
		p.Updates, p.Security, p.Removable, p.DSMUpdate, p.Sudo = fresh.Updates, fresh.Security, fresh.Removable, fresh.DSMUpdate, fresh.Sudo
		st.Probe, st.UpdatesChecked = &p, st.UpdatesTried
	}
	m.status[h.ID] = st
	m.saveLocked()
	return err
}

// refreshAll ist der Job "refresh": alle eingeschalteten Geräte abfragen (höchstens acht
// zugleich) und ihre Kacheln melden; fällige Zählungen der Updates laufen danach im Hintergrund.
func (m *monitor) refreshAll(ctx context.Context) (string, error) {
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var online, total atomic.Int32
	for _, h := range m.hosts.list() {
		if h.Disabled {
			continue
		}
		total.Add(1)
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if m.check(ctx, h, false).Online {
				online.Add(1)
			}
			if err := m.publishTile(ctx, h); err != nil {
				m.log.Warn("tile not delivered", "host", h.ID, "error", err)
			}
			m.maybeCountUpdates(h)
		}()
	}
	wg.Wait()
	return fmt.Sprintf("%d/%d online", online.Load(), total.Load()), nil
}
