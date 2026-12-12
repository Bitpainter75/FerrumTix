package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Projekte (docker compose) anlegen, übernehmen, entfernen und im Zeitfenster von selbst
// aktualisieren, auch das, in dem FerrumNix und dieses Plugin laufen.

// ProjectOpt sind die Angaben des Plugins zu einem Projekt. File merkt sich die compose-Datei:
// Docker nennt ein Projekt nur, solange es Container hat.
type ProjectOpt struct {
	File string `json:"file,omitempty"`
	Auto bool   `json:"auto,omitempty"`
}

// DockerPlan ist das Zeitfenster für die Projekte mit Auto.
type DockerPlan struct {
	Days []int  `json:"days,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

func (d DockerPlan) window(now time.Time) (time.Time, bool) {
	return UpdatePlan{Auto: true, Days: d.Days, From: d.From, To: d.To}.window(now)
}

// ProjectNew legt ein Projekt an. Mit Adopt übernimmt das Plugin die compose-Datei, die im Ordner
// schon liegt, ohne etwas zu starten.
type ProjectNew struct {
	Dir     string `json:"dir"`
	Content string `json:"content,omitempty"`
	Env     string `json:"env,omitempty"`
	Adopt   bool   `json:"adopt,omitempty"`
}

var (
	errProjectExists = errors.New("project_exists")
	errProjectFiles  = errors.New("project_files_exist")
	errProjectNone   = errors.New("project_no_file")
	errOwnProject    = errors.New("own_project")
)

// ownImage: Images von FerrumNix und FerrumTix. Ein Projekt damit braucht besondere Vorsicht: sein
// Update beendet das Plugin, das es ausführt.
func ownImage(ref string) bool {
	r, ok := parseRef(ref)
	if !ok {
		ref, _, _ = strings.Cut(ref, "@")
		if r, ok = parseRef(ref); !ok {
			return false
		}
	}
	return r.repo == "bitpainter75/ferrumnix" || r.repo == "bitpainter75/ferrumtix"
}

var systemDir = regexp.MustCompile(`^/(proc|sys|dev|run|boot|bin|sbin|lib|lib64|etc)(/|$)`)

func validProjectDir(d string) bool {
	return len(d) <= 300 && path.IsAbs(d) && path.Clean(d) == d && strings.Count(d, "/") >= 2 && utf8.ValidString(d) &&
		!strings.ContainsFunc(d, func(r rune) bool { return r < ' ' || r == 127 || r == ',' }) && !systemDir.MatchString(d)
}

func (p *ProjectNew) valid() error {
	if p == nil || !validProjectDir(p.Dir) {
		return errBadAction
	}
	if len(p.Content) > maxProjectFile || len(p.Env) > 64<<10 {
		return errTooLarge
	}
	for _, s := range []string{p.Content, p.Env} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errNotText
		}
	}
	if !p.Adopt && strings.TrimSpace(p.Content) == "" {
		return errBadAction
	}
	return nil
}

func unixText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

// composeNames in der Reihenfolge, in der docker compose sie sucht.
const composeNames = "compose.yaml compose.yml docker-compose.yaml docker-compose.yml"

// createScript legt Ordner und Dateien an. Aus stdin kommen hinter stdinMark erst die .env als
// Base64 in einer Zeile, dann die compose-Datei: nichts davon steht so in der Prozessliste.
// Vorhandene Dateien fasst es nie an; was es selbst anlegte, nimmt es bei einem Fehler zurück.
func createScript(name, dir string, env bool) string {
	d, f := shQuote(dir), shQuote(path.Join(dir, "compose.yaml"))
	e := shQuote(path.Join(dir, ".env"))
	s := "while IFS= read -r l; do [ \"$l\" = " + stdinMark + " ] && break; done; IFS= read -r env\n" +
		"for n in " + composeNames + "; do if [ -e " + d + "/$n ]; then echo \"@@exists\"; exit 3; fi; done\n"
	if env {
		s += "if [ -e " + e + " ]; then echo \"@@exists\"; exit 3; fi\n"
	}
	s += "new=; if [ ! -d " + d + " ]; then new=1; p=" + shQuote(path.Dir(dir)) + "; while [ ! -d \"$p\" ]; do p=$(dirname \"$p\"); done; mkdir -p " + d + " || { echo \"@@denied\"; exit 1; }; chown --reference=\"$p\" " + d + " 2>/dev/null; fi\n" +
		"undo() { rm -f " + f
	if env {
		s += " " + e
	}
	s += "; [ -z \"$new\" ] || rmdir " + d + " 2>/dev/null; }\n" +
		"cat >" + f + " || { undo; echo \"@@denied\"; exit 1; }\n"
	if env {
		s += "( umask 077; printf %s \"$env\" | base64 -d >" + e + " ) || { undo; echo \"@@denied\"; exit 1; }\n"
	}
	s += "chown --reference=" + d + " " + f
	if env {
		s += " " + e
	}
	s += " 2>/dev/null\n" +
		"if ! docker compose -p " + shQuote(name) + " --project-directory " + d + " -f " + f + " config -q; then undo; echo \"@@invalid\"; exit 1; fi\necho \"@@created\""
	return s
}

// projectNew führt project.create aus; gestartet wird danach wie bei jedem Projekt.
func (m *monitor) projectNew(ctx context.Context, s *session, h Host, name string, n *ProjectNew, r *actionRun) (Project, error) {
	out, err := s.dockerRun(ctx, m.dockerDirect(h), "docker compose ls -a --format json")
	if err != nil {
		return Project{}, err
	}
	cur, _ := m.hosts.get(h.ID)
	if _, known := cur.Projects[name]; known && cur.Projects[name].File != "" || slices.ContainsFunc(parseProjects(out), func(p Project) bool { return p.Name == name }) {
		return Project{}, errProjectExists
	}
	file := path.Join(n.Dir, "compose.yaml")
	if n.Adopt {
		d := shQuote(n.Dir)
		out, err := m.fileRun(ctx, s, h, "for n in "+composeNames+"; do if [ -f "+d+"/$n ]; then echo \"$n\"; exit 0; fi; done; echo none")
		if err != nil {
			return Project{}, err
		}
		found := strings.TrimSpace(out)
		if !slices.Contains(strings.Fields(composeNames), found) {
			return Project{}, errProjectNone
		}
		file = path.Join(n.Dir, found)
		fmt.Fprintln(r, "using", file)
	} else {
		fmt.Fprintln(r, "creating", file)
		script := createScript(name, n.Dir, n.Env != "")
		line, stdin := "sh -c "+shQuote(pathPrefix+script), ""
		if canRoot(h, m.get(h.ID)) {
			line, stdin = sudoWrap(h, s.pw, pathPrefix+script)
		}
		out, errOut := &limitedBuffer{max: 4 << 10}, &limitedBuffer{max: 64 << 10}
		err := runSplit(ctx, s.c, line, stdin+stdinMark+"\n"+base64.StdEncoding.EncodeToString([]byte(unixText(n.Env)))+"\n"+unixText(n.Content), out, errOut)
		if err != nil && sudoRefused(errOut.String()) {
			return Project{}, errNoSudo
		}
		io.WriteString(r, errOut.String())
		switch {
		case strings.Contains(out.String(), "@@created"):
		case strings.Contains(out.String(), "@@exists"):
			return Project{}, errProjectFiles
		case strings.Contains(out.String(), "@@invalid"):
			return Project{}, errComposeBad
		default:
			return Project{}, errFileAccess
		}
	}
	if err := m.hosts.setProject(h.ID, name, func(o *ProjectOpt) { o.File = file }); err != nil {
		return Project{}, err
	}
	return Project{Name: name, Files: file}, nil
}

// setProject ändert die Angaben zu einem Projekt; leere Angaben verschwinden.
func (s *hostStore) setProject(id, name string, f func(*ProjectOpt)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return errHostMissing
	}
	next := map[string]ProjectOpt{}
	for k, v := range s.hosts[i].Projects {
		next[k] = v
	}
	o := next[name]
	f(&o)
	if next[name] = o; o == (ProjectOpt{}) {
		delete(next, name)
	}
	s.hosts[i].Projects = next
	return s.saveLocked()
}

// setDocker speichert das Zeitfenster und welche Projekte sich von selbst aktualisieren.
func (s *hostStore) setDocker(id string, plan DockerPlan, auto []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return errHostMissing
	}
	next := map[string]ProjectOpt{}
	for k, v := range s.hosts[i].Projects {
		if v.Auto = false; v.File != "" {
			next[k] = v
		}
	}
	for _, name := range auto {
		o := next[name]
		o.Auto = true
		next[name] = o
	}
	s.hosts[i].Projects, s.hosts[i].Docker = next, plan
	return s.saveLocked()
}

// withKnown ergänzt die Projekte, die Docker nennt, um die angelegten ohne Container.
func withKnown(list []Project, h Host) []Project {
	for name, o := range h.Projects {
		if o.File != "" && !slices.ContainsFunc(list, func(p Project) bool { return p.Name == name }) {
			list = append(list, Project{Name: name, Files: o.File})
		}
	}
	slices.SortStableFunc(list, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	return list
}

func (m *monitor) ownProject(hostID, name string) bool {
	p := m.get(hostID).Probe
	return p != nil && slices.Contains(p.OwnProjects, name)
}

// --- Das eigene Projekt ---

// pendingRun ist ein Update des Projekts, in dem das Plugin selbst läuft. Docker beendet dabei den
// Container des Plugins; der Befehl läuft auf dem Gerät weiter, und das neu gestartete Plugin holt
// das Ergebnis ab.
type pendingRun struct {
	Host    string           `json:"host"`
	Project string           `json:"project"`
	Dir     string           `json:"dir"`
	Action  string           `json:"action"`
	Started time.Time        `json:"started"`
	User    ferrumnix.Claims `json:"user"`
}

// pendingMax: so lange wartet das Plugin auf das Ergebnis.
const pendingMax = time.Hour

func (m *monitor) pendingPath() string { return filepath.Join(filepath.Dir(m.path), "pending.json") }

func (m *monitor) setPending(p *pendingRun) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending = p
	if p == nil {
		os.Remove(m.pendingPath())
		return
	}
	if b, err := json.Marshal(p); err == nil {
		os.WriteFile(m.pendingPath(), b, 0o600)
	}
}

func (m *monitor) loadPending() {
	b, err := os.ReadFile(m.pendingPath())
	var p pendingRun
	if err == nil && json.Unmarshal(b, &p) == nil && validRunDir.MatchString(p.Dir) {
		m.orphan = &p
	}
}

var validRunDir = regexp.MustCompile(`^/tmp/ferrumtix\.[0-9a-f]{16}$`)

// finishPending holt nach einem Neustart das Ergebnis des eigenen Updates (nach jeder Abfrage, bis
// es da ist) und meldet es.
func (m *monitor) finishPending(ctx context.Context) {
	m.mu.Lock()
	p := m.orphan
	m.mu.Unlock()
	if p == nil {
		return
	}
	h, ok := m.hosts.get(p.Host)
	done := func() {
		m.mu.Lock()
		m.orphan = nil
		m.mu.Unlock()
		os.Remove(m.pendingPath())
	}
	if !ok {
		done()
		return
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return // später noch einmal
	}
	defer s.Close()
	d := shQuote(p.Dir)
	out, err := s.dockerRun(ctx, m.dockerDirect(h), "if [ ! -d "+d+" ]; then echo gone; elif [ -f "+d+"/rc ]; then echo \"rc $(cat "+d+"/rc)\"; else echo running; fi")
	if err != nil {
		return
	}
	state := strings.TrimSpace(out)
	if state == "running" && m.now().Sub(p.Started) < pendingMax {
		return
	}
	note := ferrumnix.Note{Kind: "project_updated", Vars: map[string]string{"host": h.Name, "names": p.Project}, Link: "hosts/" + h.ID + "/docker", Admins: true}
	result := "ok"
	if state != "rc 0" {
		note.Kind, result = "project_failed", "failed: "+state
	}
	if err := m.core.Notify(ctx, note); err != nil {
		m.log.Warn("notify failed", "kind", note.Kind, "error", err)
		return
	}
	code := ""
	if result != "ok" {
		code = "action_failed"
	}
	m.reportDone(ctx, p.Action, result == "ok", code, m.now().Sub(p.Started))
	if m.audit != nil {
		m.audit(ctx, p.User, p.Action+" "+p.Project+" on "+h.Name+": "+result)
	}
	if state == "rc 0" || state == "gone" {
		s.dockerRun(ctx, m.dockerDirect(h), "rm -rf "+d)
	}
	done()
	m.imagesNow(ctx, h)
	m.publishTile(ctx, h)
}

// --- Automatisch aktualisieren ---

// autoProjects startet auf jedem Gerät, dessen Zeitfenster offen ist, die Projekte mit Auto: ein
// Versuch je Fenster, nie neben den Updates des Geräts.
func (m *monitor) autoProjects() {
	for _, h := range m.hosts.list() {
		auto := false
		for _, o := range h.Projects {
			auto = auto || o.Auto
		}
		st := m.get(h.ID)
		from, open := h.Docker.window(m.now())
		if !auto || !open || h.Disabled || !st.Online || st.Probe == nil || !st.Probe.Docker || !st.ProjectsTried.Before(from) || autoDue(h, st, m.now()) || m.hostBusy(h.ID) {
			continue
		}
		m.mu.Lock()
		if cur, ok := m.status[h.ID]; ok {
			cur.ProjectsTried = m.now()
			m.status[h.ID] = cur
			m.saveLocked()
		}
		m.mu.Unlock()
		go m.runProjects(h)
	}
}

// hostBusy: auf dem Gerät läuft eine Aktion, oder es steht in einer laufenden Reihe.
func (m *monitor) hostBusy(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.runs {
		if x.Host == id && x.running() {
			return true
		}
	}
	return m.batch != nil && m.batch.Running && slices.ContainsFunc(m.batch.Items, func(i BatchItem) bool {
		return i.Host == id && (i.State == "waiting" || i.State == "running")
	})
}

// dueProjects sind die Projekte mit Auto, für die es neue Images gibt, das eigene zuletzt.
func (m *monitor) dueProjects(h Host) []string {
	st := m.get(h.ID)
	fresh := st.Images.outdated()
	var out, own []string
	for name, o := range h.Projects {
		if !o.Auto {
			continue
		}
		due := slices.ContainsFunc(fresh, func(c string) bool { return st.Containers[c].Project == name })
		switch {
		case !due:
		case m.ownProject(h.ID, name):
			own = append(own, name)
		default:
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return append(out, own...)
}

// coreBusy fragt den Kern, ob ein Neustart gerade stört (im Test ersetzt).
type busyAPI interface {
	Busy(ctx context.Context) (string, error)
}

func (m *monitor) runProjects(h Host) {
	ctx := context.Background()
	m.imagesNow(ctx, h)
	var ok, failed []string
	tell := func() {
		for kind, names := range map[string][]string{"project_updated": ok, "project_failed": failed} {
			if len(names) > 0 {
				m.send(ctx, []ferrumnix.Note{{Kind: kind, Vars: map[string]string{"host": h.Name, "names": shortList(names)}, Link: "hosts/" + h.ID + "/docker", Admins: true}})
			}
		}
		ok, failed = nil, nil
	}
	for _, name := range m.dueProjects(h) {
		if m.ownProject(h.ID, name) {
			tell() // danach gibt es dieses Plugin vielleicht nicht mehr
			if !m.waitFree(ctx, h) {
				m.log.Info("own project not updated, FerrumNix was busy for the whole time window", "host", h.ID)
				continue
			}
		}
		run, err := m.startWait(h, actionRequest{Action: "project.update", Name: name})
		if err != nil {
			failed = append(failed, name)
			continue
		}
		<-run.done
		if run.OK {
			ok = append(ok, name)
		} else {
			failed = append(failed, name)
		}
	}
	tell()
}

// waitFree wartet, bis ein Neustart von FerrumNix nichts unterbricht (etwa eine Sicherung),
// höchstens bis zum Ende des Zeitfensters.
func (m *monitor) waitFree(ctx context.Context, h Host) bool {
	b, ok := m.core.(busyAPI)
	for ok {
		reason, err := b.Busy(ctx)
		if err == nil && reason == "" {
			break
		}
		time.Sleep(m.pause)
		if _, open := h.Docker.window(m.now()); !open {
			return false
		}
	}
	return true
}

// waitCore wartet nach dem Update des eigenen Projekts, bis FerrumNix wieder antwortet, sonst gingen
// Protokoll und Hinweis verloren.
func (m *monitor) waitCore(ctx context.Context) {
	b, ok := m.core.(busyAPI)
	for i := 0; ok && i < 20; i++ {
		if _, err := b.Busy(ctx); err == nil {
			return
		}
		time.Sleep(min(m.pause, 15*time.Second))
	}
}

// startWait startet eine Aktion und wartet, solange auf dem Gerät noch eine andere läuft.
func (m *monitor) startWait(h Host, req actionRequest) (*actionRun, error) {
	for i := 0; ; i++ {
		run, err := m.startAction(h, req, ferrumnix.Claims{}, m.audit)
		if err != errBusy || i >= 60 {
			return run, err
		}
		time.Sleep(m.pause)
	}
}
