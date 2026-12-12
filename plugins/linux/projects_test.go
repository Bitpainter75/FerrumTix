package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// busyCore ist ein Kern, der eine Weile beschäftigt ist.
type busyCore struct {
	*fakeCore
	left int
	asks int
}

func (b *busyCore) Busy(context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asks++
	if b.left > 0 {
		b.left--
		return "backup", nil
	}
	return "", nil
}

// fakeDocker spielt drei Projekte vor und schreibt jeden Aufruf von pull und up mit.
func fakeDocker(t *testing.T) (bin, calls string) {
	bin = t.TempDir()
	calls = filepath.Join(bin, "calls")
	os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
case "$*" in
*"compose ls"*) echo '[{"Name":"own","Status":"running(1)","ConfigFiles":"/srv/own/c.yml"},{"Name":"web","Status":"running(1)","ConfigFiles":"/srv/web/c.yml"},{"Name":"bad","Status":"running(1)","ConfigFiles":"/srv/bad/c.yml"}]' ;;
*" pull"*|*" up "*) echo "$*" >>`+calls+`; case "$*" in *bad*) echo broken >&2; exit 1;; esac; sleep 0.2 ;;
*) exit 1 ;;
esac
`), 0o755)
	return bin, calls
}

func readyHost(t *testing.T) (*monitor, Host, *busyCore, string) {
	bin, calls := fakeDocker(t)
	mon, h, core := realHost(t, bin)
	b := &busyCore{fakeCore: core}
	mon.core = b
	mon.status[h.ID] = Status{Online: true, Checked: time.Now(), Probe: &Probe{Docker: true, OwnProjects: []string{"own"}},
		Containers: map[string]ContainerWatch{"a": {Project: "own"}, "b": {Project: "web"}, "c": {Project: "bad"}, "d": {Project: "current"}},
		Images:     &ImageState{Items: []Image{{State: "new", Containers: []string{"a", "b", "c"}}, {State: "current", Containers: []string{"d"}}}}}
	if err := mon.hosts.setDocker(h.ID, DockerPlan{From: "00:00", To: "23:59"}, []string{"own", "web", "bad", "current"}); err != nil {
		t.Fatal(err)
	}
	h, _ = mon.hosts.get(h.ID)
	return mon, h, b, calls
}

func TestAutoProjects(t *testing.T) {
	mon, h, core, calls := readyHost(t)
	if got := fmt.Sprint(mon.dueProjects(h)); got != "[bad web own]" {
		t.Fatal(got)
	}
	// Das eigene Projekt wartet, bis der Kern frei ist. Den Vergleich der Images gibt es hier nicht.
	core.left = 3
	for _, name := range mon.dueProjects(h) {
		if mon.ownProject(h.ID, name) && !mon.waitFree(context.Background(), h) {
			t.Fatal("not free")
		}
		run, err := mon.startWait(h, actionRequest{Action: "project.update", Name: name})
		if err != nil {
			t.Fatal(err)
		}
		<-run.done
		if run.OK != (name != "bad") {
			t.Fatalf("%s: %v %s", name, run.OK, run.output())
		}
		mon.mu.Lock()
		st := mon.status[h.ID] // die Abfrage danach sah das falsche Docker
		st.Probe = &Probe{Docker: true, OwnProjects: []string{"own"}}
		mon.status[h.ID] = st
		mon.mu.Unlock()
	}
	if core.asks < 4 {
		t.Errorf("asked %d times", core.asks)
	}
	b, _ := os.ReadFile(calls)
	if s := string(b); strings.Count(s, "pull") != 3 || strings.Count(s, " up ") != 2 || strings.Index(s, "-p own") < strings.Index(s, "-p web") {
		t.Errorf("calls:\n%s", s)
	}
	if _, err := os.Stat(mon.pendingPath()); err == nil {
		t.Error("pending file left behind")
	}
	// Außerhalb des Fensters wartet es nicht ewig.
	core.left = 1000
	later := time.Now().Add(2 * time.Hour)
	h.Docker = DockerPlan{From: later.Format("15:04"), To: later.Add(time.Hour).Format("15:04")}
	if mon.waitFree(context.Background(), h) {
		t.Error("waited past the window")
	}
	// Das eigene Projekt lässt sich hier weder stoppen noch entfernen.
	for _, a := range []string{"project.stop", "project.remove", "project.wipe"} {
		if _, err := mon.startAction(h, actionRequest{Action: a, Name: "own"}, ferrumnix.Claims{}, nil); err != errOwnProject {
			t.Errorf("%s: %v", a, err)
		}
	}
}

// Ein Fenster, ein Versuch; nie neben einer laufenden Aktion.
func TestAutoProjectsOnce(t *testing.T) {
	mon, h, _, _ := readyHost(t)
	block := &actionRun{Host: h.ID}
	mon.runs["x"] = block
	mon.autoProjects()
	if !mon.get(h.ID).ProjectsTried.IsZero() {
		t.Fatal("started next to a running action")
	}
	block.Ended = time.Now()
	mon.autoProjects()
	first := mon.get(h.ID).ProjectsTried
	if first.IsZero() {
		t.Fatal("not started")
	}
	time.Sleep(5 * time.Millisecond)
	mon.autoProjects()
	if mon.get(h.ID).ProjectsTried != first {
		t.Fatal("second try in the same window")
	}
	for range 200 { // die gestartete Reihe zu Ende laufen lassen
		time.Sleep(20 * time.Millisecond)
		if !mon.hostBusy(h.ID) {
			break
		}
	}
}

// Das Plugin verschwindet mitten im Update des eigenen Projekts: der Befehl läuft weiter, und das
// neu gestartete Plugin meldet das Ergebnis genau einmal.
func TestOwnProjectSurvivesRestart(t *testing.T) {
	mon, h, core, _ := readyHost(t)
	dir := "/tmp/ferrumtix.00112233aabbccdd"
	os.RemoveAll(dir)
	t.Cleanup(func() { os.RemoveAll(dir) })
	marker := filepath.Join(t.TempDir(), "done")
	ctx, cancel := context.WithCancel(context.Background())
	s, err := mon.dial(ctx, h)
	if err != nil {
		t.Fatal(err)
	}
	mon.setPending(&pendingRun{Host: h.ID, Project: "own", Dir: dir, Action: "project.update", Started: time.Now()})
	end := make(chan error, 1)
	go func() {
		line, _ := sudoWrap(h, "", detachedIn(dir, "sleep 1; echo fertig; touch "+marker))
		end <- run(ctx, s.c, line, "", &actionRun{})
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	s.c.Close() // das Plugin ist weg
	<-end

	next := newMonitor(filepath.Dir(filepath.Dir(mon.path)), mon.hosts, core, slog.New(slog.DiscardHandler))
	if next.orphan == nil || next.orphan.Project != "own" {
		t.Fatalf("pending not loaded: %+v", next.orphan)
	}
	next.finishPending(context.Background())
	if len(core.notes) != 0 {
		t.Fatalf("told before the end: %+v", core.notes)
	}
	time.Sleep(1300 * time.Millisecond)
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("update died with the plugin")
	}
	next.finishPending(context.Background())
	next.finishPending(context.Background())
	if len(core.notes) != 1 || core.notes[0].Kind != "project_updated" || core.notes[0].Vars["names"] != "own" {
		t.Fatalf("notes %+v", core.notes)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("folder left behind")
	}
	if _, err := os.Stat(next.pendingPath()); err == nil {
		t.Error("pending file left behind")
	}
}

func TestProjectNewValid(t *testing.T) {
	ok := ProjectNew{Dir: "/srv/web", Content: "services: {}"}
	if err := ok.valid(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"", "web", "/", "/srv", "/srv/../etc/x", "/srv/a/", "/etc/x", "/proc/1", "/srv/a\nb", "/srv/a,b"} {
		p := ProjectNew{Dir: d, Content: "x"}
		if p.valid() == nil {
			t.Errorf("accepted %q", d)
		}
	}
	if (&ProjectNew{Dir: "/srv/web"}).valid() == nil || (&ProjectNew{Dir: "/srv/web", Content: "a\x00"}).valid() == nil {
		t.Error("accepted bad content")
	}
	if (&ProjectNew{Dir: "/srv/web", Adopt: true}).valid() != nil {
		t.Error("adopting needs no content")
	}
}

// Solange jemand zusieht, bleibt die Verbindung offen und wird wiederverwendet, sonst nicht.
func TestLiveConnections(t *testing.T) {
	mon, h, _ := realHost(t, t.TempDir())
	ctx := context.Background()
	mon.check(ctx, h, false)
	if len(mon.conns.idle) != 0 {
		t.Fatal("connection kept without anyone watching")
	}
	mon.watch(nil)
	s, err := mon.open(ctx, h)
	if err != nil {
		t.Fatal(err)
	}
	first := s.c
	s.Close()
	if s, _ = mon.open(ctx, h); s.c != first {
		t.Fatal("connection not reused")
	}
	first.Close()
	s.Close()
	if s, err = mon.open(ctx, h); err != nil || s.c == first {
		t.Fatal("dead connection reused", err)
	}
	s.Close()
	other := h
	other.User = "someone"
	if c, _ := mon.conns.take(other); c != nil {
		t.Fatal("connection of another user reused")
	}
	// Zwei Anstöße kurz nacheinander: eine Abfrage.
	before := mon.get(h.ID).Checked
	mon.checkDue(ctx, h)
	if mon.get(h.ID).Checked != before {
		t.Fatal("checked again right away")
	}
}

// --- DSM ---

const proxyAnswer = `[Line 260] Exec WebAPI:  api=SYNO.Core.AppPortal.ReverseProxy, version=1, method=list, param={}, runner=
{
   "data" : { "entries" : [ {
      "UUID" : "0f3a2b4c-1111-2222-3333-444455556666", "_key" : "k-1", "description" : "Cloud",
      "backend" : { "fqdn" : "localhost", "port" : 8080, "protocol" : 0 },
      "customize_headers" : [ { "name" : "X-Own", "value" : "a<b" }, { "name" : "Upgrade", "value" : "$http_upgrade" }, { "name" : "Connection", "value" : "$connection_upgrade" } ],
      "frontend" : { "acl" : "p-1", "fqdn" : "cloud.example.org", "https" : { "hsts" : true }, "port" : 443, "protocol" : 1 },
      "proxy_connect_timeout" : 61, "proxy_http_version" : 1, "proxy_intercept_errors" : false, "proxy_read_timeout" : 600, "proxy_send_timeout" : 300 } ] },
   "httpd_restart" : false,
   "success" : true
}
`

func entryOf(t *testing.T, cmd string) object {
	t.Helper()
	_, raw, ok := strings.Cut(cmd, " entry='")
	raw, _, _ = strings.Cut(raw, "' 2>/dev/null")
	var e object
	if !ok || json.Unmarshal([]byte(strings.ReplaceAll(raw, `'\''`, "'")), &e) != nil {
		t.Fatalf("no entry in %s", cmd)
	}
	return e
}

func TestProxyRules(t *testing.T) {
	list, err := parseProxy(proxyAnswer)
	if err != nil || len(list) != 1 {
		t.Fatal(err, list)
	}
	r := list[0]
	if r.Name != "Cloud" || !r.FromHTTPS || r.FromHost != "cloud.example.org" || r.FromPort != 443 || !r.HSTS || r.ToHTTPS || r.ToHost != "localhost" || r.ToPort != 8080 || !r.WebSocket || r.Timeout != 600 || !r.Access || fmt.Sprint(r.Headers) != "[X-Own]" {
		t.Fatalf("%+v", r)
	}
	// Ändern: nur das Verlangte, alles andere bleibt.
	r.ToPort = 9090
	cmd, old, err := proxyCommand(proxyAnswer, &r)
	if err != nil || !strings.HasPrefix(cmd, "/usr/syno/bin/synowebapi --exec api=SYNO.Core.AppPortal.ReverseProxy method=update version=1 entry=") || !strings.Contains(old, `"port":8080`) {
		t.Fatal(cmd, err)
	}
	e := entryOf(t, cmd)
	if e["_key"] != "k-1" || sub(e, "frontend")["acl"] != "p-1" || sub(e, "backend")["port"] != 9090.0 || e["proxy_send_timeout"] != 300.0 || e["proxy_connect_timeout"] != 61.0 || len(e["customize_headers"].([]any)) != 3 || !strings.Contains(cmd, "a<b") {
		t.Fatalf("%v", e)
	}
	// Websockets aus: die zwei Kopfzeilen weg, die eigene bleibt.
	r.WebSocket, r.Timeout = false, 30
	cmd, _, _ = proxyCommand(proxyAnswer, &r)
	if e = entryOf(t, cmd); len(e["customize_headers"].([]any)) != 1 || e["proxy_send_timeout"] != 30.0 {
		t.Fatalf("%v", e)
	}
	// Inzwischen geändert oder weg.
	r.Etag = "old"
	if _, _, err := proxyCommand(proxyAnswer, &r); err != errProxyChanged {
		t.Fatal(err)
	}
	n := ProxyRule{Name: "It's new", FromPort: 80, ToHost: "10.0.0.5", ToPort: 3000, WebSocket: true, HSTS: true}
	if !n.valid() {
		t.Fatal("rejected")
	}
	cmd, _, err = proxyCommand(proxyAnswer, &n)
	e = entryOf(t, cmd)
	from := sub(e, "frontend")
	if fqdn, ok := from["fqdn"]; err != nil || !strings.Contains(cmd, "method=create") || !ok || fqdn != nil || e["description"] != "It's new" || e["UUID"] != nil || sub(from, "https")["hsts"] != false || len(e["customize_headers"].([]any)) != 2 || e["proxy_read_timeout"] != 60.0 {
		t.Fatalf("%v %v", err, e)
	}
	for _, bad := range []ProxyRule{{}, {Name: "x", FromPort: 80, ToHost: "a b", ToPort: 1}, {Name: "x", FromPort: 0, ToHost: "a", ToPort: 1}, {Name: "x", FromPort: 80, ToHost: "a", ToPort: 70000}, {Name: "x", FromHost: "a/b", FromPort: 80, ToHost: "a", ToPort: 1}, {Name: "x", FromPort: 80, ToHost: "*.a", ToPort: 1}, {Name: "x", UUID: "'; reboot", FromPort: 80, ToHost: "a", ToPort: 1}} {
		if bad.valid() {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestWebAPIAnswers(t *testing.T) {
	for in, want := range map[string]error{
		`{"success":true}`: nil,
		"noise {\"a\":1}\n{\"error\":{\"code\":4154},\"success\":false}\n": errProxyTaken,
		`{"error":{"code":4155},"success":false}`:                          errProxyPort,
		"":           errDSM,
		"not json {": errDSM,
	} {
		if _, err := parseWebAPI(in); err != want {
			t.Errorf("%q: %v", in, err)
		}
	}
	s, err := parseShares(`{"data":{"shares":[{"name":"photo","vol_path":"/volume1","desc":"Bilder","encryption":1,"enable_recycle_bin":true,"quota_value":1024,"share_quota_used":512.5,"support_snapshot":true},{"name":"docker","vol_path":"/volume2","encryption":false}]},"success":true}`)
	if err != nil || len(s) != 2 || s[0].Name != "docker" || s[0].Encrypted || !s[1].Encrypted || !s[1].RecycleBin || s[1].QuotaMB != 1024 || s[1].UsedMB != 512 || !s[1].Snapshots {
		t.Errorf("%v %+v", err, s)
	}
	sn, err := parseShareSnapshots(`{"data":{"snapshots":[{"desc":"FerrumTix: vor Umbau","lock":false,"schedule_snapshot":false,"time":"GMT+01-2026.12.10-09.00.00"},{"desc":"","lock":true,"schedule_snapshot":true,"time":"GMT+02-2026.12.12-09.00.00"}],"total":2},"success":true}`)
	if err != nil || len(sn) != 2 || sn[0].Own || !sn[0].Auto || !sn[1].Own {
		t.Errorf("%v %+v", err, sn)
	}
	for _, r := range []actionRequest{{Action: "share.snapshot", Name: "a/b"}, {Action: "share.snapshot", Name: ""}, {Action: "share.delsnapshot", Name: "photo", Paths: []string{"x'; rm"}}, {Action: "share.delsnapshot", Name: "photo"}, {Action: "replica.sync", Name: "x'; rm -rf"}, {Action: "share.snapshot", Name: "photo", Text: "a\nb"}, {Action: "proxy.delete"}, {Action: "proxy.save"}} {
		if validDSM(r) {
			t.Errorf("accepted %+v", r)
		}
	}
	if !validDSM(actionRequest{Action: "share.delsnapshot", Name: "Müllers Fotos", Paths: []string{"GMT+01-2026.12.10-09.00.00"}}) {
		t.Error("rejected a valid snapshot")
	}
}
