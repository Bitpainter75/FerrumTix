package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"golang.org/x/crypto/ssh"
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
	// Gemeldet: was schon als Hinweis ging, damit er nicht bei jeder Prüfung wiederkommt.
	NotifiedDown bool     `json:"notifiedDown,omitempty"`
	NotifiedFull []string `json:"notifiedFull,omitempty"`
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
}

// monitor prüft die Geräte und hält ihren Zustand (status.json im Datenordner).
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
}

func newMonitor(dir string, hosts *hostStore, core coreAPI, log *slog.Logger) *monitor {
	// Der Zustand ist Zwischenspeicher: er liegt unter cache/, das die Sicherung von FerrumNix
	// auslässt, wenn der Datenordner unter <data>/plugins/<id> liegt. Eine frühere status.json im
	// Datenordner selbst wird einmal übernommen.
	cache := filepath.Join(dir, "cache")
	os.MkdirAll(cache, 0o700)
	m := &monitor{hosts: hosts, core: core, log: log, path: filepath.Join(cache, "status.json"), now: time.Now,
		status: map[string]Status{}, runs: map[string]*actionRun{}}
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

// check fragt ein Gerät ab und vermerkt das Ergebnis; Hinweise bei Wechseln.
func (m *monitor) check(ctx context.Context, h Host) Status {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	probe, err := m.probe(ctx, h)
	now := m.now()
	m.mu.Lock()
	prev := m.status[h.ID]
	st := prev
	st.Checked = now
	if err != nil {
		st.Online = false
		st.Error = errCode(err)
	} else {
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
	}
	m.status[h.ID] = st
	m.saveLocked()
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
	for _, e := range []error{errNoCredential, errHostKeyChanged, errHostKeyMissing, errAuthFailed, errConnect} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "probe_failed"
}

func (m *monitor) probe(ctx context.Context, h Host) (Probe, error) {
	c, _, err := connect(ctx, m.core, h)
	if err != nil {
		return Probe{}, err
	}
	defer c.Close()
	var out bytes.Buffer
	// Das Skript endet auch dann mit Fehlercode, wenn nur ein Teil fehlt (etwa systemctl); zählt
	// nur, dass etwas zurückkam.
	if err := runScript(ctx, c, probeScript, &out); err != nil && out.Len() == 0 {
		return Probe{}, err
	}
	return parseProbe(out.String()), nil
}

// runScript führt ein Shell-Skript über stdin aus (keine Länge der Befehlszeile, kein Quoting).
func runScript(ctx context.Context, c *ssh.Client, script string, out *bytes.Buffer) error {
	return run(ctx, c, "sh -s", script, out)
}

// refreshAll ist der Job "refresh": alle eingeschalteten Geräte prüfen (höchstens vier zugleich),
// danach die Kachel melden.
func (m *monitor) refreshAll(ctx context.Context) (string, error) {
	hosts := m.hosts.list()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, h := range hosts {
		if h.Disabled {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(h Host) {
			defer wg.Done()
			defer func() { <-sem }()
			m.check(ctx, h)
		}(h)
	}
	wg.Wait()
	online, total := 0, 0
	for _, h := range hosts {
		if h.Disabled {
			continue
		}
		total++
		if m.get(h.ID).Online {
			online++
		}
	}
	if err := m.publishTile(ctx); err != nil {
		m.log.Warn("tile not delivered", "error", err)
	}
	return fmt.Sprintf("%d/%d online", online, total), nil
}

// tileItem ist ein Eintrag der Kachel (status-list).
type tileItem struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	Link   string `json:"link,omitempty"`
}

// publishTile meldet die Kachel "status": je Gerät Zustand und eine kurze Angabe, Probleme zuerst.
// Die Angaben sind sprachneutral (Zahlen und Zeichen), weil die Kachel für alle Konten gleich ist.
func (m *monitor) publishTile(ctx context.Context) error {
	items := []tileItem{}
	for _, h := range m.hosts.list() {
		if h.Disabled {
			continue
		}
		st := m.get(h.ID)
		items = append(items, tileItem{Name: h.Name, State: st.level(), Detail: tileDetail(st), Link: "hosts/" + h.ID})
	}
	rank := map[string]int{"error": 0, "warning": 1, "unknown": 2, "ok": 3}
	sort.SliceStable(items, func(i, j int) bool { return rank[items[i].State] < rank[items[j].State] })
	return m.core.SetTile(ctx, "status", map[string]any{"items": items})
}

func tileDetail(st Status) string {
	if !st.Online {
		if st.Error != "" {
			return st.Error
		}
		return ""
	}
	p := st.Probe
	if p == nil {
		return ""
	}
	parts := []string{}
	if len(p.Load) > 0 {
		parts = append(parts, fmt.Sprintf("load %.2f", p.Load[0]))
	}
	maxPct := 0
	for _, d := range p.Disks {
		maxPct = max(maxPct, d.UsedPct())
	}
	if len(p.Disks) > 0 {
		parts = append(parts, fmt.Sprintf("disk %d %%", maxPct))
	}
	if p.Updates > 0 {
		parts = append(parts, fmt.Sprintf("%d updates", p.Updates))
	}
	if p.Reboot {
		parts = append(parts, "reboot")
	}
	return strings.Join(parts, ", ")
}

// --- Aktionen: Updates suchen, Updates einspielen, Neustart ---

// actionRun ist eine laufende oder beendete Aktion mit ihrer Ausgabe.
type actionRun struct {
	ID      string    `json:"id"`
	Host    string    `json:"host"`
	Action  string    `json:"action"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`

	mu  sync.Mutex
	out bytes.Buffer
}

// maxRunOutput begrenzt die gemerkte Ausgabe einer Aktion.
const maxRunOutput = 512 << 10

func (r *actionRun) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.out.Len() < maxRunOutput {
		r.out.Write(b[:min(len(b), maxRunOutput-r.out.Len())])
	}
	return len(b), nil
}

// snapshot gibt eine Kopie für die Oberfläche.
func (r *actionRun) snapshot() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return map[string]any{"id": r.ID, "host": r.Host, "action": r.Action, "started": r.Started, "ended": r.Ended,
		"running": r.Ended.IsZero(), "ok": r.OK, "error": r.Error, "output": r.out.String()}
}

var errBadAction = errors.New("bad_action")
var errBusy = errors.New("busy")

// startAction startet eine Aktion im Hintergrund. Je Gerät läuft höchstens eine.
func (m *monitor) startAction(h Host, action string, user ferrumnix.Claims, audit func(context.Context, ferrumnix.Claims, string) error) (*actionRun, error) {
	if action != "refresh" && action != "upgrade" && action != "reboot" {
		return nil, errBadAction
	}
	b := make([]byte, 8)
	rand.Read(b)
	r := &actionRun{ID: hex.EncodeToString(b), Host: h.ID, Action: action, Started: m.now()}
	m.mu.Lock()
	for _, x := range m.runs {
		if x.Host == h.ID && x.Ended.IsZero() {
			m.mu.Unlock()
			return nil, errBusy
		}
	}
	m.runs[r.ID] = r
	m.order = append(m.order, r.ID)
	for len(m.order) > 50 {
		delete(m.runs, m.order[0])
		m.order = m.order[1:]
	}
	m.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		err := m.doAction(ctx, h, action, r)
		r.mu.Lock()
		r.Ended, r.OK = m.now(), err == nil
		if err != nil {
			r.Error = errCode(err)
			if r.Error == "probe_failed" {
				r.Error = "action_failed"
			}
		}
		r.mu.Unlock()
		result := "ok"
		if err != nil {
			result = "failed: " + err.Error()
		}
		if audit != nil {
			audit(context.WithoutCancel(ctx), user, fmt.Sprintf("%s on %s: %s", action, h.Name, result))
		}
		if action != "reboot" {
			m.check(context.WithoutCancel(ctx), h)
			m.publishTile(context.WithoutCancel(ctx))
		}
	}()
	return r, nil
}

func (m *monitor) doAction(ctx context.Context, h Host, action string, r *actionRun) error {
	c, pw, err := connect(ctx, m.core, h)
	if err != nil {
		return err
	}
	defer c.Close()
	var cmd string
	switch action {
	case "reboot":
		cmd = "systemctl reboot || shutdown -r now"
	default:
		st := m.get(h.ID)
		pkg := ""
		if st.Probe != nil {
			pkg = st.Probe.Pkg
		}
		uc, ok := updateCommands[pkg]
		if !ok {
			return errBadAction
		}
		cmd = uc.upgrade
		if action == "refresh" {
			if uc.refresh == "" {
				fmt.Fprintln(r, "nothing to refresh, the package list is checked on every probe")
				return nil
			}
			cmd = uc.refresh
		}
	}
	line, stdin := sudoWrap(h, pw, cmd)
	fmt.Fprintf(r, "$ %s\n", cmd)
	err = run(ctx, c, line, stdin, r)
	if action == "reboot" && err != nil && strings.Contains(err.Error(), "without exit status") {
		// Die Verbindung bricht beim Neustart ab: das ist der Erfolg.
		return nil
	}
	return err
}

func (m *monitor) runOf(id string) (*actionRun, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	return r, ok
}
