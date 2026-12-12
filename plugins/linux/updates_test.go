package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

func TestWindow(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	night := UpdatePlan{Auto: true, From: "23:00", To: "04:00", Days: []int{6}} // Samstag auf Sonntag
	for s, want := range map[string]string{
		"2026-12-12 23:30": "2026-12-12 23:00", "2026-12-13 03:59": "2026-12-12 23:00", // 12.12.2026 ist ein Samstag
		"2026-12-13 04:00": "", "2026-12-12 03:00": "", "2026-12-13 23:30": "", "2026-12-12 22:59": "",
	} {
		from, ok := night.window(at(s))
		if ok != (want != "") || (ok && !from.Equal(at(want))) {
			t.Errorf("%s: %v %v", s, from, ok)
		}
	}
	day := UpdatePlan{Auto: true, From: "02:00", To: "05:00"}
	if _, ok := day.window(at("2026-12-15 02:00")); !ok {
		t.Error("every day")
	}
	day.Auto = false
	if _, ok := day.window(at("2026-12-15 02:00")); ok {
		t.Error("off")
	}
	day.Auto = true
	h := Host{User: "root", Updates: day}
	st := Status{Online: true, Probe: &Probe{Pkg: "apt", Updates: 3}}
	now := at("2026-12-15 03:00")
	if !autoDue(h, st, now) {
		t.Error("due")
	}
	st.AutoTried = at("2026-12-15 02:01")
	if autoDue(h, st, now) || !autoDue(h, st, now.AddDate(0, 0, 1)) {
		t.Error("once per window")
	}
	st.AutoTried, st.Probe.Pkg = time.Time{}, "dsm"
	if autoDue(h, st, now) {
		t.Error("never on DSM")
	}
	for _, bad := range []UpdatePlan{{Auto: true, From: "2:00", To: "05:00"}, {Auto: true, From: "02:00", To: "02:00"}, {Days: []int{7}}, {Keep: 11},
		{Snapshot: true}, {Snapshot: true, Node: "pve1", GuestType: "qemu", GuestID: 5}} {
		if bad.normalize() {
			t.Errorf("accepted %+v", bad)
		}
	}
	if u := (UpdatePlan{Snapshot: true, Node: "pve1", GuestType: "lxc", GuestID: 101}); !u.normalize() || u.Keep != 3 {
		t.Error("snapshot plan")
	}
}

func TestDetached(t *testing.T) {
	out, err := exec.Command("sh", "-c", detached(`echo "it's one"; sleep 1; echo two >&2; exit 7`)).CombinedOutput()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 7 || string(out) != "it's one\ntwo\n" {
		t.Fatalf("%v %q", err, out)
	}
	// Bricht die Sitzung ab, läuft das Kommando trotzdem zu Ende.
	mark := filepath.Join(t.TempDir(), "done")
	cmd := exec.Command("sh", "-c", detached("sleep 2; echo yes >"+shQuote(mark)))
	cmd.Start()
	time.Sleep(500 * time.Millisecond)
	cmd.Process.Kill()
	cmd.Wait()
	time.Sleep(2500 * time.Millisecond)
	if b, _ := os.ReadFile(mark); string(b) != "yes\n" {
		t.Fatalf("stopped with the session: %q", b)
	}
}

func TestOldSnapshots(t *testing.T) {
	list := []Snapshot{{Name: "fnx_upd_20261212_020000"}, {Name: "before_update"}, {Name: "fnx_upd_20261210_020000"}, {Name: "fnx_upd_20261211_020000"}, {Name: "fnx_upd_mine"}}
	if got := strings.Join(oldSnapshots(list, 2), ","); got != "fnx_upd_20261210_020000" {
		t.Fatal(got)
	}
	if oldSnapshots(list, 3) != nil {
		t.Fatal("nothing to remove")
	}
}

func TestTags(t *testing.T) {
	got := cleanTags([]string{" Familie ", "familie", "", "a,b", strings.Repeat("ü", 40)})
	if strings.Join(got, "|") != "Familie|a b|"+strings.Repeat("ü", 30) {
		t.Fatalf("%q", got)
	}
}

func TestBatch(t *testing.T) {
	dir := t.TempDir()
	hosts, _ := openHosts(dir)
	core := &fakeCore{secrets: map[string]string{}, tiles: map[string]any{}}
	mon := newMonitor(dir, hosts, core, slog.New(slog.DiscardHandler))
	for _, id := range []string{"pve", "a", "b"} {
		hosts.add(Host{ID: id, Name: id, Address: "127.0.0.1", Port: 1, User: "root", Auth: "key"})
		p := &Probe{Pkg: "apt", Updates: 1}
		if id == "pve" {
			p.PVE = "8"
		}
		mon.status[id] = Status{Online: true, Probe: p}
	}
	if _, err := mon.startBatch([]string{"a"}, "reboot", false, ferrumnix.Claims{}, nil); err != errBadAction {
		t.Fatal(err)
	}
	b, err := mon.startBatch([]string{"pve", "a", "a", "gone", "b"}, "upgrade", false, ferrumnix.Claims{}, nil)
	if err != nil || len(b.Items) != 3 || b.Items[0].Host != "a" || b.Items[2].Host != "pve" {
		t.Fatalf("%v %+v", err, b)
	}
	for i := 0; mon.batchOf().Running; i++ {
		if i > 100 {
			t.Fatal("does not end")
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, x := range mon.batchOf().Items {
		if x.State != "failed" || x.Error == "" || x.Run == "" {
			t.Fatalf("%+v", x)
		}
	}
	// Ohne den verlangten Snapshot wird nichts eingespielt.
	h, _ := hosts.get("a")
	h.Updates = UpdatePlan{Snapshot: true, Keep: 1, Node: "gone", GuestType: "lxc", GuestID: 101}
	hosts.update(h)
	r := &actionRun{}
	if err := mon.doAction(context.Background(), h, actionRequest{Action: "upgrade"}, r); err != errSnapshot || strings.Contains(r.output(), "apt") {
		t.Fatalf("%v %q", err, r.output())
	}
}
