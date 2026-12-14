package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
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
	NotifiedDown   bool     `json:"notifiedDown,omitempty"`
	NotifiedFull   []string `json:"notifiedFull,omitempty"`
	NotifiedRaid   []string `json:"notifiedRaid,omitempty"`
	NotifiedFailed []string `json:"notifiedFailed,omitempty"`
	NotifiedHigh   []string `json:"notifiedHigh,omitempty"`
	// HighSince: seit wann CPU bzw. Speicher über der Schwelle liegen.
	HighSince map[string]time.Time `json:"highSince,omitempty"`
	// Fails: vergebliche Abfragen in Folge; QuietUntil: bis dahin kein Hinweis auf einen Ausfall.
	Fails      int       `json:"fails,omitempty"`
	FailSince  time.Time `json:"failSince,omitzero"`
	QuietUntil time.Time `json:"quietUntil,omitzero"`
	// Off: hier heruntergefahren; bis das Gerät wieder da ist, kein Hinweis auf einen Ausfall.
	Off time.Time `json:"off,omitzero"`
	// Images: Vergleich mit den Registrys (images.go).
	Images *ImageState `json:"images,omitempty"`
	// AutoTried: Beginn der letzten automatischen Updates.
	AutoTried time.Time `json:"autoTried,omitzero"`
	// Containers: Beobachtung der Container; ContainersTried die letzte Frage danach mit sudo.
	Containers      map[string]ContainerWatch `json:"containers,omitempty"`
	ContainersTried time.Time                 `json:"containersTried,omitzero"`
	// ProjectsTried: Beginn der letzten automatischen Aktualisierung von Projekten.
	ProjectsTried time.Time `json:"projectsTried,omitzero"`
	// Health: Zustand der Datenträger (health.go).
	Health *Health `json:"health,omitempty"`
	// Temperaturen der Laufwerke (drivetemp.go): letzter Versuch, letzte Messung, seit wann über der
	// Grenze, was gemeldet ist, und die Zähler für Lesen und Schreiben der letzten Messung.
	TempsTried  time.Time            `json:"tempsTried,omitzero"`
	TempsRead   time.Time            `json:"tempsRead,omitzero"`
	HotSince    map[string]time.Time `json:"hotSince,omitempty"`
	NotifiedHot []string             `json:"notifiedHot,omitempty"`
	DriveIO     map[string]string    `json:"driveIO,omitempty"`
}

// level fasst den Zustand für Kachel und Liste zusammen: ok, warning, error, unknown. a liefert die
// Schwelle für volle Platten.
func (s Status) level(a Alerts) string {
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
	health := s.Health.level()
	if health == "error" {
		return health
	}
	if health != "" || len(s.NotifiedHot) > 0 || p.Reboot || len(p.Failed) > 0 || p.Security > 0 || len(s.trouble()) > 0 {
		return "warning"
	}
	for _, d := range p.Disks {
		if a.Disk > 0 && d.UsedPct() >= a.Disk {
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
	last   map[string]counters // Zählerstände der vorigen Abfrage

	history  *historyStore
	batch    *Batch
	terms    terminals
	registry *registryClient
	audit    auditFunc // Protokoll für automatische Updates
	// done meldet das Ende jeder Aktion an das Diagnose-Log von FerrumNix (ohne Namen).
	done  func(ctx context.Context, action string, ok bool, code string, took time.Duration) error
	pause time.Duration // Wartezeit zwischen zwei Versuchen (im Test kurz)
	// pending ist das laufende Update des eigenen Projekts, orphan eines von vor dem Neustart.
	pending, orphan *pendingRun

	downloads downloadStore // vorbereitete Downloads aus Snapshots
	conns     connPool
	liveUntil time.Time // bis dahin sieht jemand zu (watch)
	lastAll   time.Time
	checking  map[string]bool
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
		status: map[string]Status{}, runs: map[string]*actionRun{}, locks: map[string]*sync.Mutex{},
		last: map[string]counters{}, history: openHistory(dir), registry: newRegistryClient(), pause: 30 * time.Second, checking: map[string]bool{}}
	m.loadPending()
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
	m.conns.drop(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.NoSudo, st.UpdatesTried, st.GuestsTried, st.ContainersTried = false, time.Time{}, time.Time{}, time.Time{}
		m.status[id] = st
		m.saveLocked()
	}
}

func (m *monitor) forget(id string) {
	m.conns.drop(id)
	m.mu.Lock()
	delete(m.status, id)
	delete(m.last, id)
	m.saveLocked()
	m.mu.Unlock()
	m.history.forget(id)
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
	if cur, ok := m.hosts.get(h.ID); ok {
		h.Alerts = cur.Alerts // h kann aus der Zeit vor einer Änderung stammen
	}
	var notes []ferrumnix.Note
	if err != nil {
		st.Online = false
		st.Error = errCode(err)
	} else {
		if probe.sudoDocker {
			st.ContainersTried = now
		}
		switch {
		case probe.containersAsked:
			notes = watchContainers(h, &st, probe.containers, now)
		case !probe.Docker:
			st.Containers = nil
		}
		up, total, asked := probe.GuestsUp, probe.GuestsTotal, probe.guestsAsked
		probe.keepSlow(prev.Probe)
		if asked {
			probe.GuestsUp, probe.GuestsTotal = up, total
			st.GuestsTried = now
		}
		// Auslastung und Durchsatz ergeben sich erst aus dem Unterschied zur vorigen Abfrage.
		probe.raw.at = now
		cpu, rx, tx := probe.raw.since(m.last[h.ID])
		m.last[h.ID] = probe.raw
		if !math.IsNaN(cpu) {
			probe.CPUPct = &cpu
		}
		if !math.IsNaN(rx) {
			probe.NetRx, probe.NetTx = &rx, &tx
		}
		st.Online, st.Error, st.Probe, st.LastOnline = true, "", &probe, now
	}
	notes = append(notes, evaluate(h, &st, isUnreachable(err), now)...)
	// Während der Abfrage entfernt: nicht wieder anlegen.
	if _, known := m.hosts.get(h.ID); known {
		m.status[h.ID] = st
		m.saveLocked()
		if err == nil {
			m.history.add(h.ID, now, measuresOf(st.Probe))
		}
	} else {
		delete(m.last, h.ID)
	}
	m.mu.Unlock()
	m.send(ctx, notes)
	return st
}

func (m *monitor) send(ctx context.Context, notes []ferrumnix.Note) {
	for _, n := range notes {
		if err := m.core.Notify(context.WithoutCancel(ctx), n); err != nil {
			m.log.Warn("notify failed", "kind", n.Kind, "error", err)
		}
	}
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
	for _, e := range []error{errSnapGone, errOnlyLinks, errSnapLocked, errReplicaBusy, errReplicaNot, errNoSpace, errProjectExists, errProjectFiles, errProjectNone, errComposeBad, errFileAccess, errOwnProject, errProxyChanged, errProxyTaken, errProxyPort, errProxyHost, errDSM, errGuestChanged, errTooMuch, errSnapshot, errNoCredential, errHostKeyChanged, errHostKeyMissing, errAuthFailed, errConnect, errNoSudo, errBadAction} {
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
	// Ohne eigenes Recht an Docker braucht die Frage sudo, und das steht jedes Mal im Protokoll des
	// Geräts: dann seltener.
	if p.Docker && !p.DockerSock && canRoot(h, before) && m.now().Sub(before.ContainersTried) >= guestsEvery {
		p.sudoDocker = true
		if out, err := s.root(ctx, containerStatesScript); err == nil {
			parseInto(&p, out)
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
		m.healthNow(ctx, h)
		m.imagesNow(ctx, h)
		if err := m.publishTile(ctx, h); err != nil {
			m.log.Warn("tile not delivered", "error", err)
		}
	}()
}

// healthNow prüft die Datenträger, wenn das Plugin dort root werden kann.
func (m *monitor) healthNow(ctx context.Context, h Host) {
	if !canRoot(h, m.get(h.ID)) {
		return
	}
	if err := m.checkHealth(ctx, h); err != nil {
		m.log.Info("disks not checked", "error", err)
	}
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
	var notes []ferrumnix.Note
	defer func() { m.send(ctx, notes) }() // erst nach dem Freigeben der Sperre
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.status[h.ID]
	if !ok {
		return err
	}
	st.UpdatesTried, st.NoSudo = m.now(), noSudo
	if err == nil && st.Probe != nil {
		if cur, ok := m.hosts.get(h.ID); ok {
			h.Alerts, h.Updates = cur.Alerts, cur.Updates
		}
		notes = updateNotes(h, st.Probe, &fresh, !st.UpdatesChecked.IsZero())
		// Eine neue Probe, weil andere die bisherige gerade lesen können.
		p := *st.Probe
		p.Updates, p.Security, p.Removable, p.DSMUpdate, p.Sudo = fresh.Updates, fresh.Security, fresh.Removable, fresh.DSMUpdate, fresh.Sudo
		st.Probe, st.UpdatesChecked = &p, st.UpdatesTried
	}
	m.status[h.ID] = st
	m.saveLocked()
	return err
}

// updateNotes meldet neue Updates: wenn vorher keine da waren, neue für die Sicherheit dazukommen oder
// Synology eine neue Fassung von DSM anbietet. Nicht bei der ersten Zählung eines Servers und nicht,
// wenn er sie ohnehin selbst einspielt.
func updateNotes(h Host, prev, now *Probe, counted bool) []ferrumnix.Note {
	if !counted || h.alerts().UpdatesOff {
		return nil
	}
	var notes []ferrumnix.Note
	add := func(kind string, vars map[string]string) {
		vars["host"] = h.Name
		notes = append(notes, ferrumnix.Note{Kind: kind, Vars: vars, Link: "hosts/" + h.ID, Admins: true})
	}
	if now.Updates > 0 && (prev.Updates == 0 || now.Security > prev.Security) && !h.Updates.Auto {
		add("updates_new", map[string]string{"count": strconv.Itoa(now.Updates), "security": strconv.Itoa(now.Security)})
	}
	if now.DSMUpdate != "" && now.DSMUpdate != prev.DSMUpdate {
		add("dsm_new", map[string]string{"version": now.DSMUpdate})
	}
	return notes
}

// refreshAll ist der Job "refresh": alle eingeschalteten Geräte abfragen (höchstens acht
// zugleich) und ihre Kacheln melden; fällige Zählungen der Updates laufen danach im Hintergrund.
func (m *monitor) refreshAll(ctx context.Context) (string, error) { return m.refresh(ctx, false) }

// refresh fragt mit force auch Geräte ab, die eben erst geprüft wurden ("Alle prüfen").
func (m *monitor) refresh(ctx context.Context, force bool) (string, error) {
	m.mu.Lock()
	// Ruft der Kern öfter als jede Minute, hat jemand die Übersicht offen.
	if now := m.now(); !force && now.Sub(m.lastAll) < 45*time.Second {
		m.liveUntil = now.Add(liveFor)
	}
	m.lastAll = m.now()
	m.mu.Unlock()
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
			if force {
				m.check(ctx, h, true)
				m.publishTile(ctx, h)
			} else {
				m.checkDue(ctx, h)
			}
			if m.get(h.ID).Online {
				online.Add(1)
			}
			m.maybeCountUpdates(h)
			m.maybeTemps(h)
		}()
	}
	wg.Wait()
	m.finishPending(ctx)
	m.autoUpdates()
	m.autoProjects()
	return fmt.Sprintf("%d/%d online", online.Load(), total.Load()), nil
}
