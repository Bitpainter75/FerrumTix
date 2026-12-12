package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Container im Auge behalten: ausgefallen, nicht gesund, in einer Neustart-Schleife. Dazu die
// Einzelheiten eines Containers, sein Verbrauch und die Volumes.

// containerStatesScript nennt den Zustand jedes Containers. "ctok" heißt, dass Docker geantwortet
// hat: ohne diese Zeile gilt der vorige Stand weiter, statt dass alle Container verschwinden.
const containerStatesScript = `c=$(docker ps -aq 2>/dev/null) && { echo "ctok=1"; [ -z "$c" ] || docker inspect --format 'ct={{.Name}}|{{.State.Status}}|{{.State.ExitCode}}|{{.RestartCount}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}|{{.HostConfig.RestartPolicy.Name}}|{{index .Config.Labels "com.docker.compose.project"}}|{{.Config.Image}}' $c 2>/dev/null; }`

// containerProbe ist ein Container in einer Abfrage.
type containerProbe struct {
	Name, State    string
	Exit, Restarts int
	Health, Policy string
	Project, Image string
}

func parseContainerProbe(v string) (containerProbe, bool) {
	f := strings.Split(v, "|")
	if len(f) != 8 {
		return containerProbe{}, false
	}
	exit, _ := strconv.Atoi(f[2])
	restarts, _ := strconv.Atoi(f[3])
	return containerProbe{Name: strings.TrimPrefix(f[0], "/"), State: f[1], Exit: exit, Restarts: restarts, Health: f[4], Policy: f[5], Project: f[6], Image: f[7]}, true
}

// ContainerWatch ist, was sich das Plugin zu einem Container von Abfrage zu Abfrage merkt.
type ContainerWatch struct {
	Project string `json:"project,omitempty"`
	Up      bool   `json:"up,omitempty"`    // lief schon einmal unter Beobachtung
	Quiet   bool   `json:"quiet,omitempty"` // aus dem Plugin gestoppt: kein Ausfall
	// Bad ist der Befund (stopped, unhealthy, loop) seit Since; Told, sobald er lange genug
	// besteht und damit zählt.
	Bad   string    `json:"bad,omitempty"`
	Since time.Time `json:"since,omitzero"`
	Told  bool      `json:"told,omitempty"`
	// Zählung der Neustarts durch Docker: Base seit BaseAt, Last der letzte Stand, LastAt die
	// letzte Änderung.
	Base   int       `json:"base,omitempty"`
	BaseAt time.Time `json:"baseAt,omitzero"`
	Last   int       `json:"last,omitempty"`
	LastAt time.Time `json:"lastAt,omitzero"`
}

const (
	loopRestarts = 3                // so viele Neustarts ...
	loopWindow   = 10 * time.Minute // ... in dieser Zeit gelten als Schleife
)

// badGrace: so lange muss ein Befund bestehen. Ein Container, der für ein Update oder eine
// Sicherung kurz steht, meldet nichts.
var badGrace = map[string]time.Duration{"stopped": 5 * time.Minute, "unhealthy": 2 * time.Minute, "loop": 0}

// watch schreibt die Beobachtung eines Containers fort.
func (w ContainerWatch) watch(c containerProbe, now time.Time) ContainerWatch {
	w.Project = c.Project
	if w.BaseAt.IsZero() || c.Restarts < w.Last { // neu oder neu erstellt
		w.Base, w.Last, w.BaseAt, w.LastAt = c.Restarts, c.Restarts, now, time.Time{}
	}
	if c.Restarts > w.Last {
		w.Last, w.LastAt = c.Restarts, now
	}
	loop := w.Last-w.Base >= loopRestarts && now.Sub(w.LastAt) < loopWindow
	if !loop && now.Sub(w.BaseAt) >= loopWindow {
		w.Base, w.BaseAt = w.Last, now
	}
	bad := ""
	switch {
	case loop && (c.State == "running" || c.State == "restarting"):
		bad = "loop"
	case c.State == "running" && c.Health == "unhealthy":
		bad = "unhealthy"
	case (c.State == "exited" || c.State == "dead") && w.Up && !w.Quiet && c.unexpectedEnd():
		bad = "stopped"
	}
	if c.State == "running" {
		w.Up, w.Quiet = true, false
	}
	if bad != w.Bad {
		w.Bad, w.Since = bad, now
	}
	return w
}

// unexpectedEnd: Container, die laufen sollen (Neustart-Regel), oder die mit einem Fehler endeten.
// 137 und 143 sind das Ende durch ein Signal, also meist ein Stopp von Hand.
func (c containerProbe) unexpectedEnd() bool {
	if c.Policy == "always" || c.Policy == "unless-stopped" {
		return true
	}
	return c.Exit != 0 && c.Exit != 137 && c.Exit != 143
}

// watchContainers schreibt alle Beobachtungen fort und liefert die fälligen Hinweise, gleiche
// zusammengefasst: startet Docker neu, kommt ein Hinweis statt zwanzig.
func watchContainers(h Host, st *Status, list []containerProbe, now time.Time) []ferrumnix.Note {
	old := st.Containers
	st.Containers = map[string]ContainerWatch{}
	byKind := map[string][]string{}
	for _, c := range list {
		w := old[c.Name].watch(c, now)
		switch {
		case w.Bad == "" && w.Told:
			w.Told = false
			byKind["container_ok"] = append(byKind["container_ok"], c.Name)
		case w.Bad != "" && !w.Told && now.Sub(w.Since) >= badGrace[w.Bad]:
			w.Told = true
			byKind["container_"+w.Bad] = append(byKind["container_"+w.Bad], c.Name)
		}
		st.Containers[c.Name] = w
	}
	if h.alerts().ContainersOff {
		return nil
	}
	var notes []ferrumnix.Note
	for _, kind := range []string{"container_stopped", "container_unhealthy", "container_loop", "container_ok"} {
		if names := byKind[kind]; len(names) > 0 {
			notes = append(notes, ferrumnix.Note{Kind: kind, Vars: map[string]string{"host": h.Name, "names": shortList(names)}, Link: "hosts/" + h.ID + "/docker/containers", Admins: true})
		}
	}
	return notes
}

// shortList nennt höchstens fünf Namen, den Rest als Zahl.
func shortList(names []string) string {
	names = slices.Sorted(slices.Values(names))
	if len(names) > 5 {
		return strings.Join(names[:5], ", ") + fmt.Sprintf(" +%d", len(names)-5)
	}
	return strings.Join(names, ", ")
}

// Trouble ist ein Container mit einem Befund, für Seite und Kachel.
type Trouble struct {
	Name string    `json:"name"`
	Bad  string    `json:"bad"`
	At   time.Time `json:"at"`
}

func (s Status) trouble() []Trouble {
	var out []Trouble
	for name, w := range s.Containers {
		if w.Told && w.Bad != "" {
			out = append(out, Trouble{Name: name, Bad: w.Bad, At: w.Since})
		}
	}
	slices.SortFunc(out, func(a, b Trouble) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// quietContainers merkt sich, dass das Plugin Container absichtlich stoppt: einen mit Namen oder
// alle eines Projekts.
func (m *monitor) quietContainers(id string, req actionRequest) {
	project := req.Action == "project.stop" || req.Action == "project.remove" || req.Action == "project.wipe"
	if !project && req.Action != "container.stop" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.status[id]
	if !ok {
		return
	}
	next := map[string]ContainerWatch{} // neu, weil andere die bisherige gerade lesen können
	for name, w := range st.Containers {
		if project && w.Project == req.Name || !project && name == req.Name {
			w.Quiet = true
		}
		next[name] = w
	}
	st.Containers = next
	m.status[id] = st
}

// --- Verbrauch ---

// ContainerStats ist der Verbrauch eines laufenden Containers. CPU in Prozent eines Kerns.
type ContainerStats struct {
	CPU      float64 `json:"cpu"`
	Mem      int64   `json:"mem"`
	MemLimit int64   `json:"memLimit"`
	NetRx    int64   `json:"netRx"` // seit dem Start
	NetTx    int64   `json:"netTx"`
	PIDs     int     `json:"pids"`
}

const statsCommand = `# ferrumtix:stats
docker stats --no-stream --format '{{json .}}'`

func parseStats(out string) map[string]ContainerStats {
	res := map[string]ContainerStats{}
	for _, l := range lines(out) {
		var x struct{ Name, CPUPerc, MemUsage, NetIO, PIDs string }
		if json.Unmarshal([]byte(l), &x) != nil || x.Name == "" {
			continue
		}
		s := ContainerStats{}
		s.CPU, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(x.CPUPerc), "%"), 64)
		s.Mem, s.MemLimit = sizePair(x.MemUsage)
		s.NetRx, s.NetTx = sizePair(x.NetIO)
		s.PIDs, _ = strconv.Atoi(strings.TrimSpace(x.PIDs))
		res[x.Name] = s
	}
	return res
}

func sizePair(s string) (int64, int64) {
	a, b, _ := strings.Cut(s, "/")
	return parseSize(a), parseSize(b)
}

// parseSize liest Größen, wie Docker sie schreibt ("20.5MiB", "1.2kB", "0B"). Unlesbares ist 0.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if i <= 0 {
		return 0
	}
	f, err := strconv.ParseFloat(s[:i], 64)
	unit, ok := map[string]float64{"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12, "KIB": 1 << 10, "MIB": 1 << 20, "GIB": 1 << 30, "TIB": 1 << 40}[strings.ToUpper(strings.TrimSpace(s[i:]))]
	if err != nil || !ok {
		return 0
	}
	return int64(f * unit)
}

// --- Einzelheiten ---

// ContainerInfo sind die Einzelheiten eines Containers. Umgebungsvariablen und Befehl fehlen mit
// Absicht: dort stehen oft Kennwörter.
type ContainerInfo struct {
	Image      string             `json:"image"`
	ImageID    string             `json:"imageId"`
	Created    time.Time          `json:"created,omitzero"`
	Started    time.Time          `json:"started,omitzero"`
	Finished   time.Time          `json:"finished,omitzero"`
	ExitCode   int                `json:"exitCode"`
	Error      string             `json:"error,omitempty"`
	OOMKilled  bool               `json:"oomKilled,omitempty"`
	Restarts   int                `json:"restarts"`
	Policy     string             `json:"policy"`
	User       string             `json:"user,omitempty"`
	Privileged bool               `json:"privileged,omitempty"`
	MemLimit   int64              `json:"memLimit,omitempty"`
	Health     string             `json:"health,omitempty"`
	HealthLog  string             `json:"healthLog,omitempty"` // letzte Ausgabe der Prüfung
	Mounts     []ContainerMount   `json:"mounts"`
	Networks   []ContainerNetwork `json:"networks"`
}

// ContainerMount ist ein Volume oder ein eingebundener Ordner.
type ContainerMount struct {
	Type   string `json:"type"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source"`
	Target string `json:"target"`
	RW     bool   `json:"rw"`
}

// ContainerNetwork ist ein Netzwerk mit der Adresse des Containers darin.
type ContainerNetwork struct {
	Name string `json:"name"`
	IP   string `json:"ip,omitempty"`
}

func parseContainerInfo(out string) (ContainerInfo, bool) {
	var list []struct {
		Created      string
		Image        string
		RestartCount int
		State        struct {
			ExitCode              int
			Error                 string
			OOMKilled             bool
			StartedAt, FinishedAt string
			Health                *struct {
				Status string
				Log    []struct{ Output string }
			}
		}
		Config     struct{ Image, User string }
		HostConfig struct {
			RestartPolicy struct{ Name string }
			Privileged    bool
			Memory        int64
		}
		Mounts []struct {
			Type, Name, Source, Destination string
			RW                              bool
		}
		NetworkSettings struct {
			Networks map[string]struct{ IPAddress, GlobalIPv6Address string }
		}
	}
	if json.Unmarshal([]byte(out), &list) != nil || len(list) != 1 {
		return ContainerInfo{}, false
	}
	c := list[0]
	at := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil || t.Year() < 2000 {
			return time.Time{}
		}
		return t
	}
	i := ContainerInfo{Image: c.Config.Image, ImageID: strings.TrimPrefix(c.Image, "sha256:"), Created: at(c.Created), Started: at(c.State.StartedAt), Finished: at(c.State.FinishedAt),
		ExitCode: c.State.ExitCode, Error: c.State.Error, OOMKilled: c.State.OOMKilled, Restarts: c.RestartCount, Policy: c.HostConfig.RestartPolicy.Name, User: c.Config.User,
		Privileged: c.HostConfig.Privileged, MemLimit: c.HostConfig.Memory, Mounts: []ContainerMount{}, Networks: []ContainerNetwork{}}
	if len(i.ImageID) > 12 {
		i.ImageID = i.ImageID[:12]
	}
	if h := c.State.Health; h != nil {
		i.Health = h.Status
		if n := len(h.Log); n > 0 {
			r := []rune(strings.TrimSpace(h.Log[n-1].Output))
			i.HealthLog = string(r[:min(len(r), 500)])
		}
	}
	for _, x := range c.Mounts {
		i.Mounts = append(i.Mounts, ContainerMount{Type: x.Type, Name: x.Name, Source: x.Source, Target: x.Destination, RW: x.RW})
	}
	slices.SortFunc(i.Mounts, func(a, b ContainerMount) int { return strings.Compare(a.Target, b.Target) })
	for name, n := range c.NetworkSettings.Networks {
		ip := n.IPAddress
		if ip == "" {
			ip = n.GlobalIPv6Address
		}
		i.Networks = append(i.Networks, ContainerNetwork{Name: name, IP: ip})
	}
	slices.SortFunc(i.Networks, func(a, b ContainerNetwork) int { return strings.Compare(a.Name, b.Name) })
	return i, true
}

func (m *monitor) containerInfo(ctx context.Context, h Host, name string) (ContainerInfo, error) {
	if !validContainer.MatchString(name) {
		return ContainerInfo{}, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return ContainerInfo{}, err
	}
	defer s.Close()
	out, err := s.dockerRun(ctx, m.dockerDirect(h), "docker container inspect "+shQuote(name))
	if err != nil {
		return ContainerInfo{}, err
	}
	i, ok := parseContainerInfo(out)
	if !ok {
		return i, errBadAction
	}
	return i, nil
}

// --- Volumes ---

// Volume ist ein Volume von Docker; UsedBy sind die Container, auch gestoppte, die es einbinden.
type Volume struct {
	Name   string   `json:"name"`
	Driver string   `json:"driver"`
	Size   int64    `json:"size"` // -1: unbekannt
	UsedBy []string `json:"usedBy"`
}

const volumesCommand = `# ferrumtix:volumes
v=$(docker volume ls --format '{{.Name}}|{{.Driver}}') || exit 1
echo "@@volumes"; printf '%s\n' "$v"
echo "@@used"; c=$(docker ps -aq); [ -z "$c" ] || docker inspect --format '{{$n := .Name}}{{range .Mounts}}{{if eq .Type "volume"}}{{.Name}}|{{$n}}{{println}}{{end}}{{end}}' $c
echo "@@sizes"; docker system df -v --format '{{json .Volumes}}' 2>/dev/null
true`

func parseVolumes(out string) []Volume {
	sec := sections(out)
	used := map[string][]string{}
	for _, l := range lines(sec["used"]) {
		if v, c, ok := strings.Cut(l, "|"); ok {
			used[v] = append(used[v], strings.TrimPrefix(c, "/"))
		}
	}
	size := map[string]int64{}
	var df []struct{ Name, Size string }
	json.Unmarshal([]byte(strings.TrimSpace(sec["sizes"])), &df)
	for _, x := range df {
		if x.Size != "" && x.Size != "N/A" {
			size[x.Name] = parseSize(x.Size)
		}
	}
	res := []Volume{}
	for _, l := range lines(sec["volumes"]) {
		name, driver, _ := strings.Cut(l, "|")
		v := Volume{Name: name, Driver: driver, Size: -1, UsedBy: slices.Compact(slices.Sorted(slices.Values(used[name])))}
		if n, ok := size[name]; ok {
			v.Size = n
		}
		if v.UsedBy == nil {
			v.UsedBy = []string{}
		}
		res = append(res, v)
	}
	// Unbenutzte zuerst: um die geht es beim Aufräumen.
	slices.SortStableFunc(res, func(a, b Volume) int {
		if (len(a.UsedBy) == 0) != (len(b.UsedBy) == 0) {
			if len(a.UsedBy) == 0 {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return res
}
