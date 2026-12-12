package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// actionRequest ist eine Aktion an einem Gerät. Alles außer Action gehört nur zu den Aktionen an
// einem Gast, Container, Projekt oder Paket; jeder Wert wird gegen ein enges Muster geprüft, ehe er
// in einen Befehl kommt.
type actionRequest struct {
	Action  string `json:"action"`
	Type    string `json:"type,omitempty"`
	ID      int    `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Storage string `json:"storage,omitempty"`
	// Set und Clone gehören zu guest.set und guest.clone (guests.go).
	Set   *GuestSet   `json:"set,omitempty"`
	Clone *GuestClone `json:"clone,omitempty"`
	// Project gehört zu project.create, Proxy zu proxy.save und proxy.delete, Text ist die Notiz
	// bzw. die Kennung eines Snapshots einer Freigabe.
	Project *ProjectNew `json:"project,omitempty"`
	Proxy   *ProxyRule  `json:"proxy,omitempty"`
	Text    string      `json:"text,omitempty"`
	// Paths und Folder gehören zu share.restore: Auswahl im Snapshot und Name des neuen Ordners. Bei
	// share.delsnapshot stehen in Paths die Zeiten der Snapshots.
	Paths  []string `json:"paths,omitempty"`
	Folder string   `json:"folder,omitempty"`
}

// label ist die Aktion für das Protokoll.
func (r actionRequest) label() string {
	parts := []string{r.Action}
	if r.ID > 0 {
		parts = append(parts, r.Type+"/"+strconv.Itoa(r.ID))
	}
	for _, s := range []string{r.Name, r.Storage} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if r.Set != nil {
		parts = append(parts, r.Set.changes())
	}
	if r.Clone != nil {
		parts = append(parts, "to", strconv.Itoa(r.Clone.ID), r.Clone.Name, r.Clone.Storage)
	}
	if r.Project != nil {
		parts = append(parts, r.Project.Dir)
	}
	if r.Proxy != nil {
		parts = append(parts, r.Proxy.Name, r.Proxy.FromHost)
	}
	if r.Text != "" {
		parts = append(parts, r.Text)
	}
	if len(r.Paths) > 0 {
		if r.Folder != "" {
			parts = append(parts, strconv.Itoa(len(r.Paths))+" items to", r.Folder)
		} else if len(r.Paths) > 5 {
			parts = append(parts, strconv.Itoa(len(r.Paths))+" snapshots")
		} else {
			parts = append(parts, strings.Join(r.Paths, ", "))
		}
	}
	return strings.Join(parts, " ")
}

// updateCommands sind die Befehle je Paketverwaltung, ohne Rückfragen. refresh erneuert nur die
// Paketlisten ("Updates suchen"), autoremove entfernt nicht mehr benötigte Pakete. DSM fehlt mit
// Absicht: Updates von DSM werden nur gemeldet.
var updateCommands = map[string]struct{ refresh, upgrade, autoremove string }{
	"apt": {"apt-get update", "DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confold dist-upgrade",
		"DEBIAN_FRONTEND=noninteractive apt-get -y autoremove"},
	"zypper": {"zypper --non-interactive refresh", "zypper --non-interactive update --auto-agree-with-licenses", ""},
	// pacman: kein "pacman -Sy" allein (Teil-Updates); checkupdates nutzt eine eigene Datenbank.
	"pacman": {"", "pacman -Syu --noconfirm", ""},
	"dnf":    {"dnf -y makecache", "dnf -y upgrade", ""},
}

// command baut den Befehl einer Aktion. docker sagt, dass er nur Rechte an Docker braucht.
// Projekte und guest.set fehlen hier: ihr Befehl entsteht erst aus dem, was das Gerät nennt
// (doAction).
func command(r actionRequest, p *Probe) (cmd string, docker bool, err error) {
	pkg := ""
	if p != nil {
		pkg = p.Pkg
	}
	ok := false
	switch {
	case r.Action == "reboot":
		cmd, ok = "systemctl reboot || shutdown -r now", true
	case r.Action == "shutdown":
		cmd, ok = "systemctl poweroff || shutdown -h now", true
	case r.Action == "refresh":
		// Leer bei pacman: doAction sagt, dass nichts zu tun ist.
		var uc struct{ refresh, upgrade, autoremove string }
		uc, ok = updateCommands[pkg]
		cmd = uc.refresh
	case r.Action == "upgrade":
		cmd = updateCommands[pkg].upgrade
		ok = cmd != ""
	case r.Action == "autoremove":
		cmd = updateCommands[pkg].autoremove
		ok = cmd != ""
	case r.Action == "images.prune":
		cmd, docker, ok = "docker image prune -a -f", true, true
	case r.Action == "volume.remove":
		cmd, docker, ok = "docker volume rm "+shQuote(r.Name), true, validContainer.MatchString(r.Name)
	case containerCommands[r.Action] != "":
		cmd, docker, ok = containerCommands[r.Action]+" "+shQuote(r.Name), true, validContainer.MatchString(r.Name)
	case strings.HasPrefix(r.Action, "guest."):
		cmd, ok = guestCommand(r)
	case strings.HasPrefix(r.Action, "package."):
		cmd, ok = packageCommand(r)
	}
	if !ok {
		return "", false, errBadAction
	}
	return cmd, docker, nil
}

// actionRun ist eine laufende oder beendete Aktion mit ihrer Ausgabe.
type actionRun struct {
	ID      string
	Host    string
	Request actionRequest
	Started time.Time
	Ended   time.Time
	OK      bool
	Error   string

	user ferrumnix.Claims
	done chan struct{} // geschlossen am Ende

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

func (r *actionRun) running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Ended.IsZero()
}

func (r *actionRun) output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

// snapshot gibt eine Kopie für die Oberfläche.
func (r *actionRun) snapshot() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return map[string]any{"id": r.ID, "host": r.Host, "action": r.Request.Action, "target": r.Request.Name, "started": r.Started,
		"running": r.Ended.IsZero(), "ok": r.OK, "error": r.Error, "output": r.out.String()}
}

var errBadAction = errors.New("bad_action")
var errBusy = errors.New("busy")
var errSnapshot = errors.New("snapshot_failed")

// startAction startet eine Aktion im Hintergrund. Je Gerät läuft höchstens eine.
func (m *monitor) startAction(h Host, req actionRequest, user ferrumnix.Claims, audit func(context.Context, ferrumnix.Claims, string) error) (*actionRun, error) {
	if req.Action == "project.create" {
		if !validProject.MatchString(req.Name) {
			return nil, errBadAction
		}
		if err := req.Project.valid(); err != nil {
			return nil, err
		}
	} else if strings.HasPrefix(req.Action, "project.") {
		if _, ok := projectCommand(req.Action, Project{}); !ok || !validProject.MatchString(req.Name) {
			return nil, errBadAction
		}
		if m.ownProject(h.ID, req.Name) && (req.Action == "project.remove" || req.Action == "project.wipe" || req.Action == "project.stop") {
			return nil, errOwnProject
		}
	} else if strings.HasPrefix(req.Action, "share.") || strings.HasPrefix(req.Action, "proxy.") || strings.HasPrefix(req.Action, "replica.") {
		if p := m.get(h.ID).Probe; p == nil || p.DSM == "" || !validDSM(req) {
			return nil, errBadAction
		}
	} else if req.Action == "guest.set" {
		if !validGuest(req.Type, req.ID) || !req.Set.valid() {
			return nil, errBadAction
		}
	} else if _, _, err := command(req, m.get(h.ID).Probe); err != nil {
		return nil, err
	}
	b := make([]byte, 8)
	rand.Read(b)
	r := &actionRun{ID: hex.EncodeToString(b), Host: h.ID, Request: req, Started: m.now(), user: user, done: make(chan struct{})}
	m.mu.Lock()
	for _, x := range m.runs {
		if x.Host == h.ID && x.running() {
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
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		// Nie zugleich mit dem Suchen nach Updates im Hintergrund: beide wollen die Sperre der
		// Paketverwaltung.
		lock := m.hostLock(h.ID)
		lock.Lock()
		defer lock.Unlock()
		m.quietContainers(h.ID, req)
		err := m.doAction(ctx, h, req, r)
		if err == nil {
			m.quietContainers(h.ID, req)
		}
		if req.Action == "shutdown" && err == nil {
			m.turnedOff(h.ID)
		}
		if req.Action == "reboot" && err == nil {
			m.quiet(h.ID, rebootQuiet)
		}
		after := context.WithoutCancel(ctx)
		if strings.HasPrefix(req.Action, "project.") && m.ownProject(h.ID, req.Name) {
			m.waitCore(after)
		}
		// Erst den neuen Stand holen, dann die Aktion als beendet melden: die Oberfläche lädt ihn
		// genau dann.
		if req.Action != "reboot" && req.Action != "shutdown" {
			if strings.HasPrefix(req.Action, "project.") || strings.HasPrefix(req.Action, "container.") {
				m.askContainers(h.ID)
			}
			m.check(after, h, strings.HasPrefix(req.Action, "guest."))
			if slices.Contains([]string{"project.update", "project.start", "project.create", "project.remove", "project.wipe", "container.remove"}, req.Action) {
				m.imagesNow(after, h)
			}
			if req.Action == "refresh" || req.Action == "upgrade" || req.Action == "autoremove" {
				if err == nil {
					m.setNoSudo(h.ID, false)
				}
				m.countUpdates(after, h, false)
			}
		}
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
		m.reportDone(after, req.Action, err == nil, logCode(r.Error, err), r.Ended.Sub(r.Started))
		if audit != nil {
			audit(after, user, fmt.Sprintf("%s on %s: %s", req.label(), h.Name, result))
		}
		m.publishTile(after, h)
		close(r.done)
	}()
	return r, nil
}

// dsmNumber ist die Nummer, die DSM zu einem Fehler nennt.
var dsmNumber = regexp.MustCompile(`\((\d+)\)$`)

// logCode ist der Fehlercode für das Diagnose-Log, bei DSM mit seiner Nummer.
func logCode(code string, err error) string {
	if errors.Is(err, errDSM) {
		if n := dsmNumber.FindStringSubmatch(err.Error()); n != nil {
			return code + "_" + n[1]
		}
	}
	return code
}

func (m *monitor) reportDone(ctx context.Context, action string, ok bool, code string, took time.Duration) {
	m.log.Info("action done", "action", action, "ok", ok, "error", code, "ms", took.Milliseconds())
	if m.done == nil {
		return
	}
	if err := m.done(ctx, action, ok, code, took); err != nil {
		m.log.Warn("action not reported", "error", err)
	}
}

func (m *monitor) doAction(ctx context.Context, h Host, req actionRequest, r *actionRun) error {
	if req.Action == "upgrade" {
		if cur, ok := m.hosts.get(h.ID); ok && cur.Updates.Snapshot {
			if err := m.snapshotBefore(ctx, cur.Updates, r); err != nil {
				return err
			}
		}
	}
	s, err := m.open(ctx, h)
	if err != nil {
		return err
	}
	defer s.Close()
	direct := m.dockerDirect(h)
	var cmd string
	docker := false
	own := false
	if strings.HasPrefix(req.Action, "share.") || strings.HasPrefix(req.Action, "proxy.") || strings.HasPrefix(req.Action, "replica.") {
		return m.dsmAction(ctx, s, req, r)
	} else if strings.HasPrefix(req.Action, "project.") {
		var p Project
		action := req.Action
		if action == "project.create" {
			if p, err = m.projectNew(ctx, s, h, req.Name, req.Project, r); err != nil || req.Project.Adopt {
				return err
			}
			action = "project.start"
		} else if p, err = m.project(ctx, s, h, req.Name); err != nil {
			return err
		}
		cmd, _ = projectCommand(action, p)
		docker = true
		own = m.ownProject(h.ID, req.Name)
	} else if req.Action == "guest.set" {
		cfg, err := m.readGuest(ctx, s, req.Type, req.ID)
		if err != nil {
			return err
		}
		if cmd, err = cfg.setCommand(req.Type, req.ID, req.Set); err != nil {
			return err
		}
		if cmd == "" {
			fmt.Fprintln(r, "nothing to change")
			return nil
		}
	} else if cmd, docker, err = command(req, m.get(h.ID).Probe); err != nil {
		return err
	}
	if cmd == "" {
		fmt.Fprintln(r, "nothing to refresh, the package list is checked on every search")
		return nil
	}
	fmt.Fprintf(r, "$ %s\n", cmd)
	switch req.Action {
	case "upgrade", "autoremove", "guest.clone", "guest.backup", "project.update", "project.start", "project.create", "project.restart":
		// Läuft lange und darf nicht halb fertig stehen bleiben, wenn die Verbindung abreißt.
		if !own {
			cmd = detached(cmd)
			break
		}
		// Das eigene Projekt: Docker beendet dabei vielleicht dieses Plugin. Nach dem Neustart holt
		// finishPending das Ergebnis aus dem Ordner ab.
		dir := "/tmp/ferrumtix." + r.ID
		m.setPending(&pendingRun{Host: h.ID, Project: req.Name, Dir: dir, Action: req.Action, Started: m.now(), User: r.user})
		defer func() {
			s.dockerRun(context.WithoutCancel(ctx), direct, "rm -rf "+dir)
			m.setPending(nil)
		}()
		cmd = detachedIn(dir, cmd)
	}
	line, stdin := sudoWrap(h, s.pw, pathPrefix+cmd)
	if docker && direct {
		line, stdin = "sh -c "+shQuote(pathPrefix+cmd), ""
	}
	err = run(ctx, s.c, line, stdin, r)
	if (req.Action == "reboot" || req.Action == "shutdown") && err != nil && strings.Contains(err.Error(), "without exit status") {
		// Die Verbindung bricht dabei ab: das ist der Erfolg.
		return nil
	}
	if err != nil && sudoRefused(r.output()) {
		return errNoSudo
	}
	if err == nil && (req.Action == "project.remove" || req.Action == "project.wipe") {
		return m.hosts.setProject(h.ID, req.Name, func(o *ProjectOpt) { *o = ProjectOpt{} })
	}
	return err
}

// askContainers lässt die nächste Abfrage auch dort nach den Containern sehen, wo sie sudo braucht.
func (m *monitor) askContainers(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.status[id]; ok {
		st.ContainersTried = time.Time{}
		m.status[id] = st
	}
}

func (m *monitor) runOf(id string) (*actionRun, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	return r, ok
}
