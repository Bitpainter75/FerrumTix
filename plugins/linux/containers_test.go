package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"golang.org/x/crypto/ssh"
)

// Beobachtung der Container: was gemeldet wird, was nicht, und wann.
func TestWatchContainers(t *testing.T) {
	start := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	type step struct {
		min  float64
		c    string // Zustand|Exit|Neustarts|Gesundheit
		want string
	}
	for name, tc := range map[string]struct {
		policy string
		quiet  bool
		steps  []step
	}{
		"stopped is told after five minutes, once, and its return": {"unless-stopped", false, []step{{0, "running|0|0|", ""}, {1, "exited|1|0|", ""}, {5, "exited|1|0|", ""}, {6, "exited|1|0|", "container_stopped"}, {7, "exited|1|0|", ""}, {8, "running|0|0|", "container_ok"}}},
		"short stop for an update":                                 {"always", false, []step{{0, "running|0|0|", ""}, {1, "exited|0|0|", ""}, {3, "running|0|0|", ""}, {9, "running|0|0|", ""}}},
		"never seen running":                                       {"always", false, []step{{0, "exited|1|0|", ""}, {9, "exited|1|0|", ""}}},
		"job that ended well":                                      {"no", false, []step{{0, "running|0|0|", ""}, {1, "exited|0|0|", ""}, {9, "exited|0|0|", ""}}},
		"stopped by hand without a policy":                         {"no", false, []step{{0, "running|0|0|", ""}, {1, "exited|143|0|", ""}, {9, "exited|143|0|", ""}}},
		"job that failed":                                          {"no", false, []step{{0, "running|0|0|", ""}, {1, "exited|2|0|", ""}, {9, "exited|2|0|", "container_stopped"}}},
		"stopped in the plugin":                                    {"always", true, []step{{0, "running|0|0|", ""}, {1, "exited|0|0|", ""}, {9, "exited|0|0|", ""}}},
		"unhealthy after two minutes":                              {"always", false, []step{{0, "running|0|0|healthy", ""}, {1, "running|0|0|unhealthy", ""}, {3, "running|0|0|unhealthy", "container_unhealthy"}, {4, "running|0|0|healthy", "container_ok"}}},
		"restart loop, over after a while":                         {"always", false, []step{{0, "running|0|2|", ""}, {1, "restarting|1|4|", ""}, {2, "restarting|1|5|", "container_loop"}, {3, "running|0|6|", ""}, {12, "running|0|6|", ""}, {13.5, "running|0|6|", "container_ok"}}},
		"old restarts and one now and then":                        {"always", false, []step{{0, "running|0|40|", ""}, {30, "running|0|41|", ""}, {60, "running|0|42|", ""}, {90, "running|0|43|", ""}}},
	} {
		st := Status{}
		for i, s := range tc.steps {
			f := strings.Split(s.c, "|")
			c, ok := parseContainerProbe("/web|" + strings.Join(f[:3], "|") + "|" + f[3] + "|" + tc.policy + "|site|nginx")
			if !ok {
				t.Fatal("probe line")
			}
			got := ""
			for _, n := range watchContainers(Host{ID: "h", Name: "H"}, &st, []containerProbe{c}, start.Add(time.Duration(s.min*float64(time.Minute)))) {
				got += n.Kind
			}
			if got != s.want {
				t.Errorf("%s, step %d: %q, want %q", name, i, got, s.want)
			}
			if i == 0 && tc.quiet {
				w := st.Containers["web"]
				w.Quiet = true
				st.Containers["web"] = w
			}
		}
	}
	// Viele auf einmal: ein Hinweis. Abgeschaltet: keiner, der Befund bleibt trotzdem sichtbar.
	list := make([]containerProbe, 7)
	for i := range list {
		list[i] = containerProbe{Name: string(rune('a' + i)), State: "running", Health: "unhealthy"}
	}
	st := Status{}
	watchContainers(Host{}, &st, list, start)
	if n := watchContainers(Host{}, &st, list, start.Add(3*time.Minute)); len(n) != 1 || n[0].Vars["names"] != "a, b, c, d, e +2" {
		t.Errorf("notes %+v", n)
	}
	st = Status{}
	off := Host{Alerts: &Alerts{ContainersOff: true}}
	watchContainers(off, &st, list, start)
	if n := watchContainers(off, &st, list, start.Add(3*time.Minute)); n != nil || len(st.trouble()) != 7 {
		t.Errorf("notes %+v, trouble %+v", n, st.trouble())
	}
}

func TestContainerProbeLines(t *testing.T) {
	p := parseProbe("docker=1\ndockersock=1\nctok=1\nct=/fnx|running|0|0|healthy|unless-stopped|home|ghcr.io/bitpainter75/ferrumnix:latest\nct=/db|exited|0|0||no||postgres:17\nct=kaputt\n")
	if !p.containersAsked || p.ContainersTotal != 2 || p.ContainersUp != 1 || len(p.OwnProjects) != 1 || p.OwnProjects[0] != "home" {
		t.Fatalf("%+v", p)
	}
	// Antwortet Docker nicht, gilt der vorige Stand weiter.
	q := parseProbe("docker=1\ndockersock=1\n")
	if q.keepSlow(&p); q.containersAsked || q.ContainersTotal != 2 || len(q.OwnProjects) != 1 {
		t.Fatalf("%+v", q)
	}
	for ref, want := range map[string]bool{"ghcr.io/bitpainter75/ferrumtix": true, "ghcr.io/bitpainter75/ferrumnix@sha256:abc": true, "nginx": false, "ghcr.io/other/ferrumnix": false, "sha256:abc": false} {
		if ownImage(ref) != want {
			t.Error(ref)
		}
	}
}

func TestParseStatsAndVolumes(t *testing.T) {
	s := parseStats(`{"Name":"web","CPUPerc":"12.34%","MemUsage":"20.5MiB / 1.9GiB","NetIO":"1.2kB / 0B","PIDs":"7"}` + "\nkaputt\n" + `{"Name":"x","CPUPerc":"--","MemUsage":"-- / --","NetIO":"--","PIDs":"--"}`)
	if w := s["web"]; len(s) != 2 || w.CPU != 12.34 || w.Mem != 21495808 || w.MemLimit != 2040109465 || w.NetRx != 1200 || w.PIDs != 7 {
		t.Errorf("%+v", s)
	}
	v := parseVolumes("@@volumes\ndb|local\nold|local\n@@used\ndb|/pg\ndb|/backup\n\n@@sizes\n[{\"Name\":\"db\",\"Size\":\"1.5GB\"},{\"Name\":\"old\",\"Size\":\"N/A\"}]\n")
	if len(v) != 2 || v[0].Name != "old" || v[0].Size != -1 || len(v[0].UsedBy) != 0 || v[1].Size != 1500000000 || strings.Join(v[1].UsedBy, ",") != "backup,pg" {
		t.Errorf("%+v", v)
	}
}

// realHost gibt ein Gerät, das Befehle auf diesem Rechner ausführt, mit bin vorn im Pfad.
func realHost(t *testing.T, bin string) (*monitor, Host, *fakeCore) {
	t.Helper()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "test")
	sshPub, _ := ssh.NewPublicKey(pub)
	addr, port, hostKey := testSSHD(t, sshPub, "")
	core := &fakeCore{secrets: map[string]string{"ssh": string(pem.EncodeToMemory(block))}, tiles: map[string]any{}}
	dir := t.TempDir()
	hosts, _ := openHosts(dir)
	mon := newMonitor(dir, hosts, core, slog.New(slog.DiscardHandler))
	mon.pause = 10 * time.Millisecond
	// Als root angemeldet: ohne sudo; der Testserver führt alles als dieser Benutzer aus.
	h := Host{ID: "local", Name: "Local", Address: addr, Port: port, User: "root", Auth: "key", HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostKey)))}
	if err := hosts.add(h); err != nil {
		t.Fatal(err)
	}
	return mon, h, core
}

func (m *monitor) runNow(t *testing.T, h Host, req actionRequest) *actionRun {
	t.Helper()
	r, err := m.startAction(h, req, ferrumnix.Claims{}, nil)
	if err != nil {
		t.Fatalf("%s: %v", req.Action, err)
	}
	<-r.done
	return r
}

// Gegen ein echtes Docker: FTX_REAL_DOCKER nennt einen Container mit docker:dind, in dem der Ordner
// FTX_REAL_DIR unter demselben Pfad eingebunden ist.
func TestDockerReal(t *testing.T) {
	name, dir := os.Getenv("FTX_REAL_DOCKER"), os.Getenv("FTX_REAL_DIR")
	if name == "" {
		t.Skip("FTX_REAL_DOCKER not set")
	}
	bin := t.TempDir()
	podman, _ := exec.LookPath("podman")
	os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexec "+podman+" exec -i "+name+" docker \"$@\" </dev/null\n"), 0o755)
	mon, h, _ := realHost(t, bin)
	ctx := context.Background()
	mon.check(ctx, h, false)
	web := filepath.Join(dir, "web")
	compose := "services:\n  app:\n    image: busybox:1.37\n    command: sh -c 'while true; do sleep 1; done'\n    environment: [\"X=${X}\"]\n    restart: unless-stopped\n    init: true\n    volumes: [\"data:/data\"]\n    healthcheck: {test: [\"CMD-SHELL\", \"echo all good\"], interval: 1s}\nvolumes: {data: {}}\n"

	if r := mon.runNow(t, h, actionRequest{Action: "project.create", Name: "ftxweb", Project: &ProjectNew{Dir: web, Content: "services: {app: {imag: x}}\n"}}); r.Error != "compose_invalid" {
		t.Fatalf("invalid file: %q %s", r.Error, r.output())
	}
	if _, err := os.Stat(web); err == nil {
		t.Fatal("folder of the rejected project left behind")
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.create", Name: "ftxweb", Project: &ProjectNew{Dir: web, Content: compose, Env: "X=it's $5"}}); !r.OK {
		t.Fatalf("create: %s %s", r.Error, r.output())
	}
	if b, _ := os.ReadFile(filepath.Join(web, ".env")); string(b) != "X=it's $5\n" {
		t.Fatalf(".env %q", b)
	}
	if fi, _ := os.Stat(filepath.Join(web, ".env")); fi.Mode().Perm() != 0o600 {
		t.Fatalf(".env %v", fi.Mode())
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.create", Name: "ftxweb", Project: &ProjectNew{Dir: web + "2", Content: compose}}); r.Error != "project_exists" {
		t.Fatal(r.Error)
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.create", Name: "ftxother", Project: &ProjectNew{Dir: web, Content: compose}}); r.Error != "project_files_exist" {
		t.Fatal(r.Error)
	}
	time.Sleep(2 * time.Second)
	p := mon.get("local").Probe
	t.Logf("probe: %d/%d", p.ContainersUp, p.ContainersTotal)
	d, err := mon.details(ctx, h, "docker")
	if err != nil || len(d.(DockerInfo).Projects) != 1 || len(d.(DockerInfo).Containers) != 1 {
		t.Fatalf("%v %+v", err, d)
	}
	c := d.(DockerInfo).Containers[0].Name
	stats, err := mon.details(ctx, h, "stats")
	if err != nil || stats.(map[string]ContainerStats)[c].Mem == 0 {
		t.Fatalf("stats %v %+v", err, stats)
	}
	info, err := mon.containerInfo(ctx, h, c)
	if err != nil || info.Policy != "unless-stopped" || len(info.Mounts) != 1 || info.Mounts[0].Name != "ftxweb_data" || len(info.Networks) != 1 || info.Networks[0].IP == "" || info.Health != "healthy" || info.HealthLog != "all good" || info.Started.IsZero() {
		t.Fatalf("info %v %+v", err, info)
	}
	vol, err := mon.details(ctx, h, "volumes")
	if err != nil || len(vol.([]Volume)) != 1 || vol.([]Volume)[0].Size < 0 || vol.([]Volume)[0].UsedBy[0] != c {
		t.Fatalf("volumes %v %+v", err, vol)
	}
	if r := mon.runNow(t, h, actionRequest{Action: "volume.remove", Name: "ftxweb_data"}); r.OK {
		t.Fatal("volume in use removed")
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.update", Name: "ftxweb"}); !r.OK {
		t.Fatalf("update: %s", r.output())
	}
	// Entfernen lässt Volume und Dateien stehen; danach lässt sich das Projekt übernehmen.
	if r := mon.runNow(t, h, actionRequest{Action: "project.remove", Name: "ftxweb"}); !r.OK {
		t.Fatalf("remove: %s", r.output())
	}
	if d, _ := mon.details(ctx, h, "docker"); len(d.(DockerInfo).Projects) != 0 || len(d.(DockerInfo).Containers) != 0 {
		t.Fatalf("after remove %+v", d)
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.create", Name: "ftxweb", Project: &ProjectNew{Dir: web, Adopt: true}}); !r.OK {
		t.Fatalf("adopt: %s %s", r.Error, r.output())
	}
	if d, _ := mon.details(ctx, h, "docker"); len(d.(DockerInfo).Projects) != 1 || d.(DockerInfo).Projects[0].Status != "" {
		t.Fatalf("after adopt %+v", d)
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.start", Name: "ftxweb"}); !r.OK {
		t.Fatalf("start: %s", r.output())
	}
	if r := mon.runNow(t, h, actionRequest{Action: "project.wipe", Name: "ftxweb"}); !r.OK {
		t.Fatalf("wipe: %s", r.output())
	}
	if vol, _ := mon.details(ctx, h, "volumes"); len(vol.([]Volume)) != 0 {
		t.Fatalf("volumes after wipe %+v", vol)
	}
}
