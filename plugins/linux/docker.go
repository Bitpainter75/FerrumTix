package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Docker auf einem Gerät: Container, Projekte (compose), Images. Alles über die Befehlszeile von
// Docker auf dem Gerät, als der angemeldete Benutzer, wenn er an den Socket darf, sonst mit sudo.

// Container ist ein Container, laufend oder nicht.
type Container struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`  // running, exited, paused, restarting, created, dead
	Status  string `json:"status"` // "Up 3 days (healthy)"
	Health  string `json:"health,omitempty"`
	Ports   string `json:"ports,omitempty"`
	Project string `json:"project,omitempty"`
}

// Project ist ein Projekt von docker compose.
type Project struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Files  string `json:"files"`
}

// DockerInfo ist die Antwort für die Oberfläche.
type DockerInfo struct {
	Version    string      `json:"version"`
	Containers []Container `json:"containers"`
	Projects   []Project   `json:"projects"`
	Images     int         `json:"images"`
	Reclaim    string      `json:"reclaim"` // von Images belegt und ungenutzt, wie Docker es nennt
}

const dockerListCommand = `c=$(docker ps -a --no-trunc --format '{{json .}}') || exit 1
echo "@@version"; docker version --format '{{.Server.Version}}' 2>/dev/null
echo "@@ps"; printf '%s\n' "$c"
echo "@@projects"; docker compose ls -a --format json 2>/dev/null
echo "@@df"; docker system df --format '{{.Type}}|{{.TotalCount}}|{{.Reclaimable}}' 2>/dev/null
true`

// dockerRun führt einen Befehl mit Docker aus: direkt oder mit sudo.
func (s *session) dockerRun(ctx context.Context, direct bool, cmd string) (string, error) {
	if direct {
		return capture(ctx, s.c, "sh -c "+shQuote(pathPrefix+cmd), "")
	}
	return s.root(ctx, cmd)
}

func (s *session) docker(ctx context.Context, direct bool) (DockerInfo, error) {
	out, err := s.dockerRun(ctx, direct, dockerListCommand)
	return parseDocker(out, s.h), err
}

// dockerDirect: der Benutzer des Geräts darf laut letzter Abfrage selbst an den Socket.
func (m *monitor) dockerDirect(h Host) bool {
	p := m.get(h.ID).Probe
	return p != nil && p.DockerSock
}

var healthPattern = regexp.MustCompile(`\((healthy|unhealthy|health: starting)\)`)

func parseDocker(out string, h Host) DockerInfo {
	sec := sections(out)
	d := DockerInfo{Version: strings.TrimSpace(sec["version"]), Containers: []Container{}, Projects: []Project{}}
	for _, l := range lines(sec["ps"]) {
		var c struct{ ID, Names, Image, State, Status, Ports, Labels string }
		if json.Unmarshal([]byte(l), &c) != nil || c.Names == "" {
			continue
		}
		x := Container{ID: c.ID, Name: c.Names, Image: c.Image, State: c.State, Status: c.Status, Ports: c.Ports}
		if len(x.ID) > 12 {
			x.ID = x.ID[:12]
		}
		if m := healthPattern.FindStringSubmatch(c.Status); m != nil {
			x.Health = strings.TrimPrefix(m[1], "health: ")
		}
		if x.State == "" && strings.HasPrefix(c.Status, "Up") {
			x.State = "running"
		}
		for _, kv := range strings.Split(c.Labels, ",") {
			if v, ok := strings.CutPrefix(kv, "com.docker.compose.project="); ok {
				x.Project = v
			}
		}
		d.Containers = append(d.Containers, x)
	}
	sort.SliceStable(d.Containers, func(i, j int) bool {
		return strings.ToLower(d.Containers[i].Name) < strings.ToLower(d.Containers[j].Name)
	})
	d.Projects = withKnown(parseProjects(sec["projects"]), h)
	for _, l := range lines(sec["df"]) {
		if f := strings.Split(l, "|"); len(f) == 3 && f[0] == "Images" {
			d.Images, _ = strconv.Atoi(f[1])
			d.Reclaim = f[2]
		}
	}
	return d
}

func parseProjects(s string) []Project {
	var list []struct{ Name, Status, ConfigFiles string }
	out := []Project{}
	if json.Unmarshal([]byte(strings.TrimSpace(s)), &list) != nil {
		return out
	}
	for _, p := range list {
		out = append(out, Project{Name: p.Name, Status: p.Status, Files: p.ConfigFiles})
	}
	return out
}

var (
	validContainer = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	validProject   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)
)

// containerCommands sind die Aktionen an einem Container.
var containerCommands = map[string]string{
	"container.start": "docker start", "container.stop": "docker stop", "container.restart": "docker restart", "container.remove": "docker rm",
}

// projectCommand baut den Befehl für eine Aktion an einem Projekt. Die Dateien nennt Docker auf
// dem Gerät selbst, nie der Browser. Aktualisieren heißt neue Images holen und neu starten.
func projectCommand(action string, p Project) (string, bool) {
	base := "docker compose -p " + shQuote(p.Name)
	for _, f := range strings.Split(p.Files, ",") {
		if f = strings.TrimSpace(f); f != "" {
			base += " -f " + shQuote(f)
		}
	}
	switch action {
	case "project.update":
		return base + " pull && " + base + " up -d --remove-orphans", true
	case "project.start":
		return base + " up -d", true
	case "project.stop":
		return base + " stop", true
	case "project.restart":
		return base + " restart", true
	case "project.remove":
		return base + " down --remove-orphans", true
	case "project.wipe":
		return base + " down --remove-orphans -v", true
	}
	return "", false
}

// containerLogs liest die letzten Zeilen eines Containers.
func (m *monitor) containerLogs(ctx context.Context, h Host, name string) (string, error) {
	if !validContainer.MatchString(name) {
		return "", errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return "", err
	}
	defer s.Close()
	return s.dockerRun(ctx, m.dockerDirect(h), "docker logs --tail 400 -t "+shQuote(name)+" 2>&1; true")
}
