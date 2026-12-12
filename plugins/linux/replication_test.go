package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func planJSON(id, share, peer string, role int, can bool, extra string) string {
	return fmt.Sprintf(`{"plan_id":%q,"role":%d,"target_id":%q,"target_type":2,"additional":{"can_do":{"can_sync":%v},"main_site_info":{"hostname":"nas","node_id":"a","target_name":%q},"dr_site_info":{"hostname":%q,"node_id":"b","target_name":"%s-1"},"op_info":{"op_progress":{"percentage":-1}},"sync_policy":{"enabled":true,"is_send_encrypted":true,"next_trigger_time":1797000000},"retention_lock_report":{"last_snapshot":"GMT+01-2026.12.12-03.00.02"},%s}}`, id, role, share, can, share, peer, share, extra)
}

const (
	planA = "0c1f5a52-0000-4c55-9a51-0d6b1f0c1a01"
	planB = "0c1f5a52-0000-4c55-9a51-0d6b1f0c1a02"
	planC = "0c1f5a52-0000-4c55-9a51-0d6b1f0c1a03"
)

func testPlans() string {
	done := `"sync_report":{"recent_records":[{"begin_time":100,"finish_time":110,"is_done":true,"is_success":true,"sync_size_byte":5,"snapshot_version":"GMT+01-2026.12.10-03.00.02"},{"begin_time":200,"finish_time":230,"is_done":true,"is_success":false,"sync_size_byte":7,"snapshot_version":"GMT+01-2026.12.11-03.00.02"}],"syncing_record":null}`
	busy := `"sync_report":{"recent_records":[],"syncing_record":{"begin_time":300,"is_done":false,"sync_size_byte":9,"snapshot_version":"GMT+01-2026.12.09-03.00.02"}}`
	return `{"data":{"plans":[` + planJSON(planA, "photo", "backup", 1, true, done) + "," + planJSON(planB, "docker", "backup", 1, true, busy) + "," + planJSON(planC, "other", "backup", 2, true, done) + `]},"success":true}`
}

func TestReplicas(t *testing.T) {
	list, err := parseReplicas("[Line 1] Exec WebAPI\n" + testPlans())
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	// Nach Namen: docker, other-1 (hier das Ziel), photo.
	if p := list[0]; p.Name != "docker" || p.Running == nil || p.CanSync || !p.Sends {
		t.Errorf("running: %+v", p)
	}
	if p := list[1]; p.Name != "other-1" || p.Sends || p.CanSync || p.Peer != "nas" {
		t.Errorf("receiving: %+v", p)
	}
	if p := list[2]; !p.CanSync || p.Peer != "backup" || p.Last == nil || p.Last.OK || p.Last.Begin != 200 || p.Percent != -1 {
		t.Errorf("idle: %+v", p)
	}
	cmd, err := replicaSync(testPlans(), planA)
	if err != nil || !strings.Contains(cmd, "method=sync") || !strings.Contains(cmd, `plan_id='"`+planA+`"'`) || !strings.Contains(cmd, "is_send_encrypted='true'") {
		t.Error(cmd, err)
	}
	for id, want := range map[string]error{planB: errReplicaBusy, planC: errReplicaNot, "gibt-es-nicht": errReplicaNot} {
		if _, err := replicaSync(testPlans(), id); !errors.Is(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// Löschen gegen ein nachgebautes synowebapi: nur freie Snapshots, mehrere in einem Aufruf.
func TestDeleteSnapshots(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	snap := func(day string, lock bool) string {
		return fmt.Sprintf(`{"time":"GMT+01-2026.12.%s-03.00.02","desc":"","lock":%v,"schedule_snapshot":true}`, day, lock)
	}
	os.WriteFile(filepath.Join(dir, "snaps"), []byte(`{"data":{"snapshots":[`+strings.Join([]string{snap("12", false), snap("11", false), snap("10", false), snap("08", true), snap("07", false)}, ",")+`]},"success":true}`), 0o644)
	os.WriteFile(filepath.Join(dir, "plans"), []byte(testPlans()), 0o644)
	list, err := parseSnapshotsAndPlans("photo", "@@snapshots\n"+read(t, dir, "snaps")+"\n@@replicas\n"+read(t, dir, "plans")+"\n")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, x := range list {
		if x.Replica {
			kept = append(kept, x.Time[12:14]+x.Time[14:17])
		}
	}
	if len(kept) != 2 { // der neueste Stand und der der letzten gelungenen Übertragung
		t.Error("needed by replication:", kept, list)
	}
	// Eine fremde Freigabe und ein fehlendes Paket kennzeichnen nichts.
	for _, c := range [][2]string{{"homes", read(t, dir, "plans")}, {"photo", `{"error":{"code":102},"success":false}`}} {
		list, err := parseSnapshotsAndPlans(c[0], "@@snapshots\n"+read(t, dir, "snaps")+"\n@@replicas\n"+c[1]+"\n")
		if err != nil || len(list) != 5 {
			t.Fatal(list, err)
		}
		for _, x := range list {
			if x.Replica {
				t.Error("marked", c[0], x)
			}
		}
	}

	old := webAPIProgram
	webAPIProgram = filepath.Join(dir, "synowebapi")
	t.Cleanup(func() { webAPIProgram = old })
	os.WriteFile(webAPIProgram, []byte(`#!/bin/sh
case "$*" in *SYNO.DR.Plan*method=list*) cat `+dir+`/plans;; *Snapshot*method=list*) cat `+dir+`/snaps;; *) echo "$*" >>`+log+`; echo '{"success":true}';; esac
`), 0o755)
	mon, h, _ := realHost(t, t.TempDir())
	var logged []string
	mon.done = func(_ context.Context, action string, ok bool, code string, _ time.Duration) error {
		logged = append(logged, fmt.Sprint(action, " ", ok, " ", code))
		return nil
	}
	do := func(req actionRequest) string {
		mon.mu.Lock()
		mon.status[h.ID] = Status{Online: true, Probe: &Probe{DSM: "7.2.2"}}
		mon.mu.Unlock()
		r := mon.runNow(t, h, req)
		if r.OK != (r.Error == "") {
			t.Error(r.OK, r.Error)
		}
		return r.Error
	}
	day := func(d ...string) (out []string) {
		for _, x := range d {
			out = append(out, "GMT+01-2026.12."+x+"-03.00.02")
		}
		return
	}
	del := func(d ...string) string {
		return do(actionRequest{Action: "share.delsnapshot", Name: "photo", Paths: day(d...)})
	}
	for _, c := range []struct {
		err  string
		days []string
	}{{"snapshot_locked", []string{"11", "08"}}, {"snapshot_locked", []string{"12"}}, {"snapshot_locked", []string{"10"}}, {"snapshot_gone", []string{"11", "01"}}} {
		if got := del(c.days...); got != c.err {
			t.Errorf("%v: %q, want %q", c.days, got, c.err)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("something was changed: ", read(t, dir, "log"))
	}
	if got := del("11", "07"); got != "" {
		t.Error(got)
	}
	if got := do(actionRequest{Action: "replica.sync", Name: planA}); got != "" {
		t.Error(got)
	}
	if got := do(actionRequest{Action: "replica.sync", Name: planB}); got != "replica_running" {
		t.Error(got)
	}
	if want := "share.delsnapshot false snapshot_locked"; len(logged) != 7 || logged[0] != want || logged[5] != "replica.sync true " {
		t.Errorf("reported: %q", logged)
	}
	calls := strings.Split(strings.TrimSpace(read(t, dir, "log")), "\n")
	if len(calls) != 2 || !strings.Contains(calls[0], `snapshots=["GMT+01-2026.12.11-03.00.02","GMT+01-2026.12.07-03.00.02"]`) || !strings.Contains(calls[1], "method=sync") {
		t.Error(calls)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
