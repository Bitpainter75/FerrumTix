package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Updates auf mehreren Geräten, von Hand oder im Zeitfenster, auf Wunsch mit einem Snapshot des
// Gasts auf seinem Proxmox-Knoten davor.

// UpdatePlan legt fest, wie ein Gerät Updates bekommt. Leer heißt: nur von Hand, ohne Snapshot.
type UpdatePlan struct {
	Auto   bool   `json:"auto,omitempty"`
	Days   []int  `json:"days,omitempty"` // Wochentage des Beginns (0 Sonntag), leer heißt jeden Tag
	From   string `json:"from,omitempty"` // "HH:MM" in der Zeitzone des Containers
	To     string `json:"to,omitempty"`
	Reboot bool   `json:"reboot,omitempty"` // nach automatischen Updates neu starten, wenn nötig
	// Snapshot vor jedem Einspielen; Node ist das Gerät des Proxmox-Knotens, Keep wie viele der
	// eigenen Snapshots bleiben.
	Snapshot  bool   `json:"snapshot,omitempty"`
	Keep      int    `json:"keep,omitempty"`
	Node      string `json:"node,omitempty"`
	GuestType string `json:"guestType,omitempty"`
	GuestID   int    `json:"guestId,omitempty"`
}

var validClock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (u *UpdatePlan) normalize() bool {
	if u.Auto && (!validClock.MatchString(u.From) || !validClock.MatchString(u.To) || u.From == u.To) {
		return false
	}
	slices.Sort(u.Days)
	u.Days = slices.Compact(u.Days)
	if slices.ContainsFunc(u.Days, func(d int) bool { return d < 0 || d > 6 }) {
		return false
	}
	if u.Keep == 0 {
		u.Keep = 3
	}
	if u.Keep < 1 || u.Keep > 10 {
		return false
	}
	return !u.Snapshot || (validHostID.MatchString(u.Node) && validGuest(u.GuestType, u.GuestID))
}

// window liefert den Beginn des Zeitfensters, in dem now liegt. Geht es über Mitternacht, zählt der
// Wochentag des Beginns.
func (u UpdatePlan) window(now time.Time) (time.Time, bool) {
	if !u.Auto || !validClock.MatchString(u.From) || !validClock.MatchString(u.To) {
		return time.Time{}, false
	}
	at := func(day time.Time, clock string) time.Time {
		h, _ := strconv.Atoi(clock[:2])
		m, _ := strconv.Atoi(clock[3:])
		return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, now.Location())
	}
	for _, back := range []int{0, -1} {
		day := now.AddDate(0, 0, back)
		from, to := at(day, u.From), at(day, u.To)
		if u.To <= u.From {
			to = at(day.AddDate(0, 0, 1), u.To)
		}
		if !now.Before(from) && now.Before(to) && (len(u.Days) == 0 || slices.Contains(u.Days, int(from.Weekday()))) {
			return from, true
		}
	}
	return time.Time{}, false
}

// autoDue: im Fenster, noch nicht versucht, und es gibt etwas einzuspielen.
func autoDue(h Host, st Status, now time.Time) bool {
	from, ok := h.Updates.window(now)
	return ok && !h.Disabled && st.Online && st.Probe != nil && st.Probe.Updates > 0 && updateCommands[st.Probe.Pkg].upgrade != "" &&
		canRoot(h, st) && st.AutoTried.Before(from)
}

// detached führt ein Kommando losgelöst von der SSH-Sitzung aus und zeigt seine Ausgabe. Ein
// Update kann die Verbindung kappen (etwa wenn es Docker auf dem Gerät neu startet, auf dem dieses
// Plugin läuft); hinge es an der Sitzung, bliebe die Paketverwaltung halb fertig stehen.
func detached(cmd string) string { return detachedIn("", cmd) }

// detachedIn nimmt einen festen Ordner und lässt ihn stehen: so findet auch ein neu gestartetes
// Plugin das Ergebnis (projects.go, pendingRun).
func detachedIn(dir, cmd string) string {
	mk, rm := "d=$(mktemp -d /tmp/ferrumtix.XXXXXX) || exit 1", `rm -rf "$d"; `
	if dir != "" {
		mk, rm = "d="+dir+`; mkdir -m 700 "$d" || exit 1`, ""
	}
	return mk + `
command -v setsid >/dev/null 2>&1 || setsid() { "$@"; }
: >"$d/log"
( trap '' HUP; setsid sh -c 'sh -c "$2" >"$1/log" 2>&1 </dev/null; echo $? >"$1/rc.tmp"; mv "$1/rc.tmp" "$1/rc"' _ "$d" ` + shQuote(cmd) + ` >/dev/null 2>&1 </dev/null & )
tail -n +1 -f "$d/log" & t=$!
while [ ! -f "$d/rc" ]; do sleep 1; done
sleep 1; kill $t 2>/dev/null; r=$(cat "$d/rc"); ` + rm + `exit "$r"`
}

// Eigene Snapshots tragen diesen Namen; nur solche räumt das Plugin wieder weg.
const snapPrefix = "fnx_upd_"

var ownSnapshot = regexp.MustCompile(`^` + snapPrefix + `\d{8}_\d{6}$`)

// oldSnapshots sind die eigenen Snapshots jenseits der neuesten keep.
func oldSnapshots(list []Snapshot, keep int) []string {
	var own []string
	for _, s := range list {
		if ownSnapshot.MatchString(s.Name) {
			own = append(own, s.Name)
		}
	}
	slices.Sort(own) // die Zeit steht im Namen
	if len(own) <= keep {
		return nil
	}
	return own[:len(own)-keep]
}

// snapshotBefore legt vor dem Update den Snapshot des Gasts an. Scheitert er, wird nichts
// eingespielt.
func (m *monitor) snapshotBefore(ctx context.Context, u UpdatePlan, r *actionRun) error {
	node, ok := m.hosts.get(u.Node)
	if !ok {
		fmt.Fprintln(r, "the Proxmox node of this server no longer exists")
		return errSnapshot
	}
	s, err := m.open(ctx, node)
	if err != nil {
		return fmt.Errorf("%w: %w", errSnapshot, err)
	}
	defer s.Close()
	step := func(req actionRequest) error {
		cmd, ok := guestCommand(req)
		if !ok {
			return errBadAction
		}
		fmt.Fprintf(r, "[%s] $ %s\n", node.Name, cmd)
		line, stdin := sudoWrap(node, s.pw, pathPrefix+cmd)
		return run(ctx, s.c, line, stdin, r)
	}
	name := snapPrefix + m.now().Format("20060102_150405")
	if err := step(actionRequest{Action: "guest.snapshot", Type: u.GuestType, ID: u.GuestID, Name: name}); err != nil {
		return fmt.Errorf("%w: %w", errSnapshot, err)
	}
	out, err := s.root(ctx, "pvesh get /nodes/localhost/"+u.GuestType+"/"+strconv.Itoa(u.GuestID)+"/snapshot --output-format json")
	if err != nil {
		return nil // der Snapshot steht; das Aufräumen holt der nächste Lauf nach
	}
	for _, old := range oldSnapshots(parseSnapshots(out), max(1, u.Keep)) {
		if err := step(actionRequest{Action: "guest.delsnapshot", Type: u.GuestType, ID: u.GuestID, Name: old}); err != nil {
			fmt.Fprintln(r, "old snapshot not removed:", err)
		}
	}
	return nil
}

// NodeGuests sind die Gäste eines Proxmox-Knotens zur Auswahl.
type NodeGuests struct {
	Host   string  `json:"host"`
	Name   string  `json:"name"`
	Error  string  `json:"error,omitempty"`
	Guests []Guest `json:"guests"`
}

// allGuests liest die Gäste aller Knoten unter den Geräten.
func (m *monitor) allGuests(ctx context.Context) []NodeGuests {
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	out := []NodeGuests{}
	var wg sync.WaitGroup
	for _, h := range m.hosts.list() {
		st := m.get(h.ID)
		if st.Probe == nil || st.Probe.PVE == "" {
			continue
		}
		out = append(out, NodeGuests{Host: h.ID, Name: h.Name, Guests: []Guest{}})
	}
	for i := range out {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, _ := m.hosts.get(out[i].Host)
			err := func() error {
				s, err := m.open(ctx, h)
				if err != nil {
					return err
				}
				defer s.Close()
				res, err := s.root(ctx, "pvesh get /cluster/resources --type vm --output-format json")
				if err != nil {
					return err
				}
				node := strings.SplitN(m.get(h.ID).Probe.Hostname, ".", 2)[0]
				out[i].Guests = slices.DeleteFunc(parseGuests(res, node), func(g Guest) bool { return g.Template })
				return nil
			}()
			if err != nil {
				out[i].Error = errCode(err)
			}
		}()
	}
	wg.Wait()
	return out
}

// --- Reihe ---

// BatchItem ist ein Gerät in einer Reihe.
type BatchItem struct {
	Host  string `json:"host"`
	State string `json:"state"` // waiting, running, ok, failed, skipped
	Run   string `json:"run,omitempty"`
	Error string `json:"error,omitempty"`
}

// Batch arbeitet dieselbe Aktion auf mehreren Geräten ab, eines nach dem anderen: so trifft ein
// schlechtes Update nicht alle zugleich. Proxmox-Knoten kommen zuletzt, nach ihren Gästen.
type Batch struct {
	ID      string      `json:"id"`
	Action  string      `json:"action"`
	Auto    bool        `json:"auto"`
	Started time.Time   `json:"started"`
	Running bool        `json:"running"`
	Stop    bool        `json:"stop"` // nach dem laufenden Gerät aufhören
	Items   []BatchItem `json:"items"`
}

// batchOf gibt eine Kopie der laufenden oder letzten Reihe.
func (m *monitor) batchOf() *Batch {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.batch == nil {
		return nil
	}
	b := *m.batch
	b.Items = slices.Clone(b.Items)
	return &b
}

func (m *monitor) stopBatch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.batch != nil && m.batch.Running {
		m.batch.Stop = true
	}
}

type auditFunc func(context.Context, ferrumnix.Claims, string) error

// startBatch beginnt eine Reihe; es läuft höchstens eine.
func (m *monitor) startBatch(ids []string, action string, auto bool, user ferrumnix.Claims, audit auditFunc) (*Batch, error) {
	if action != "upgrade" && action != "refresh" {
		return nil, errBadAction
	}
	var nodes, rest []BatchItem
	seen := map[string]bool{}
	for _, id := range ids {
		if _, ok := m.hosts.get(id); !ok || seen[id] {
			continue
		}
		seen[id] = true
		if p := m.get(id).Probe; p != nil && p.PVE != "" {
			nodes = append(nodes, BatchItem{Host: id, State: "waiting"})
		} else {
			rest = append(rest, BatchItem{Host: id, State: "waiting"})
		}
	}
	items := append(rest, nodes...)
	if len(items) == 0 {
		return nil, errBadAction
	}
	raw := make([]byte, 8)
	rand.Read(raw)
	m.mu.Lock()
	if m.batch != nil && m.batch.Running {
		m.mu.Unlock()
		return nil, errBusy
	}
	b := &Batch{ID: hex.EncodeToString(raw), Action: action, Auto: auto, Started: m.now(), Running: true, Items: items}
	m.batch = b
	m.mu.Unlock()
	go m.runBatch(b, user, audit)
	return m.batchOf(), nil
}

func (m *monitor) runBatch(b *Batch, user ferrumnix.Claims, audit auditFunc) {
	set := func(i int, f func(*BatchItem)) {
		m.mu.Lock()
		f(&b.Items[i])
		m.mu.Unlock()
	}
	for i := range b.Items {
		m.mu.Lock()
		stop, id := b.Stop, b.Items[i].Host
		m.mu.Unlock()
		h, ok := m.hosts.get(id)
		// Ein Gerät, dessen Fenster inzwischen zu ist, kommt beim nächsten Mal dran.
		if stop || !ok || (b.Auto && !autoDue(h, m.get(id), m.now())) {
			set(i, func(x *BatchItem) { x.State = "skipped" })
			continue
		}
		if b.Auto {
			m.setAutoTried(id, m.now())
		}
		count := 0
		if p := m.get(id).Probe; p != nil {
			count = p.Updates
		}
		run, err := m.startAction(h, actionRequest{Action: b.Action}, user, audit)
		// Im Zeitfenster kann gerade ein Projekt aktualisiert werden: darauf warten.
		for i := 0; b.Auto && err == errBusy && i < 60; i++ {
			time.Sleep(m.pause)
			run, err = m.startAction(h, actionRequest{Action: b.Action}, user, audit)
		}
		if err != nil {
			set(i, func(x *BatchItem) { x.State, x.Error = "failed", errCode(err) })
			if err == errBusy {
				set(i, func(x *BatchItem) { x.Error = "busy" })
			}
		} else {
			set(i, func(x *BatchItem) { x.State, x.Run = "running", run.ID })
			<-run.done
			set(i, func(x *BatchItem) {
				if x.State = "ok"; !run.OK {
					x.State, x.Error = "failed", run.Error
				}
			})
		}
		if !b.Auto {
			continue
		}
		note := ferrumnix.Note{Kind: "auto_updated", Vars: map[string]string{"host": h.Name, "count": strconv.Itoa(count)}, Link: "hosts/" + id, Admins: true}
		if err != nil || !run.OK {
			note.Kind = "auto_failed"
		}
		m.send(context.Background(), []ferrumnix.Note{note})
		if p := m.get(id).Probe; err == nil && run.OK && h.Updates.Reboot && p != nil && p.Reboot {
			if again, err := m.startAction(h, actionRequest{Action: "reboot"}, user, audit); err == nil {
				<-again.done
			}
		}
	}
	m.mu.Lock()
	b.Running = false
	m.mu.Unlock()
}

func (m *monitor) setAutoTried(id string, t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.AutoTried = t
		m.status[id] = st
		m.saveLocked()
	}
}

// autoUpdates startet die fälligen automatischen Updates (jede Minute nach der Abfrage).
func (m *monitor) autoUpdates() {
	var ids []string
	for _, h := range m.hosts.list() {
		if autoDue(h, m.get(h.ID), m.now()) {
			ids = append(ids, h.ID)
		}
	}
	if len(ids) > 0 {
		m.startBatch(ids, "upgrade", true, ferrumnix.Claims{}, m.audit)
	}
}
