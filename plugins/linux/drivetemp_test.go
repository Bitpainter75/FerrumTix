package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriveTemperature(t *testing.T) {
	h := Host{ID: "pve", Name: "pve", Alerts: &Alerts{Minutes: 15, Drives: map[string]int{"SAS1": 65}}}
	hdd, sas, nvme := Drive{Dev: "sda", Model: "WD", Serial: "S1"}, Drive{Dev: "sdb", Serial: "SAS1"}, Drive{Dev: "nvme0n1", Serial: "N1"}
	st := Status{}
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	step := func(after time.Duration, a, b, c int) string {
		now = now.Add(after)
		hdd.Temp, sas.Temp, nvme.Temp = a, b, c
		notes := watchTemps(h, &st, []Drive{hdd, sas, nvme}, now)
		var out []string
		for _, n := range notes {
			out = append(out, n.Vars["disk"]+" "+n.Vars["temp"]+"/"+n.Vars["limit"]+" "+n.Vars["minutes"])
		}
		return strings.Join(out, ";")
	}
	for i, c := range []struct {
		after   time.Duration
		a, b, c int
		want    string
	}{
		{0, 55, 60, 69, ""}, // genau an der Grenze zählt schon, SAS hat eine eigene, NVMe die höhere
		{15 * time.Minute, 56, 60, 69, ""},
		{15 * time.Minute, 55, 60, 69, "sda (WD) 55/55 30"},
		{15 * time.Minute, 57, 60, 69, ""}, // einmal je Zustand
		{15 * time.Minute, 54, 60, 69, ""},
		{15 * time.Minute, 55, 60, 69, ""},
		{30 * time.Minute, 55, 60, 69, ""}, // pendelt an der Grenze: kein zweiter Hinweis
		{15 * time.Minute, 52, 66, 70, ""}, // abgekühlt
		{30 * time.Minute, 60, 66, 71, "sdb 66/65 30;nvme0n1 71/70 30"},
		{30 * time.Minute, 60, 66, 71, "sda (WD) 60/55 30"},
		{15 * time.Minute, 40, 40, 40, ""},
		{15 * time.Minute, 60, 40, 40, ""},
		{5 * time.Hour, 60, 40, 40, ""}, // lange nicht gemessen: die Zeit zählt neu
		{30 * time.Minute, 60, 40, 40, "sda (WD) 60/55 30"},
	} {
		if got := step(c.after, c.a, c.b, c.c); got != c.want {
			t.Errorf("step %d: %q, want %q", i, got, c.want)
		}
	}
	h.Alerts.HotOff = true
	if got := step(15*time.Minute, 90, 90, 90) + step(time.Hour, 90, 90, 90); got != "" || len(st.NotifiedHot) != 0 {
		t.Errorf("switched off: %q %v", got, st.NotifiedHot)
	}
}

// Früher gespeicherte Hinweise kennen die neuen Felder nicht und bekommen die Vorgaben.
func TestAlertDefaultsForOldHosts(t *testing.T) {
	a := Host{Alerts: &Alerts{Down: true, Minutes: 15}}.alerts()
	if a.HotHDD != 55 || a.HotNVMe != 70 || a.HotMinutes != 30 || a.HotOff || a.UpdatesOff || !a.valid() {
		t.Fatalf("%+v", a)
	}
	for _, bad := range []Alerts{{HotHDD: 20}, {HotNVMe: 200}, {HotMinutes: 5000}, {Drives: map[string]int{"x": 5}}, {Drives: map[string]int{strings.Repeat("x", 200): 50}}} {
		bad.Minutes = 15
		if bad.filled().valid() {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestTempCommandSkipsIdleDrives(t *testing.T) {
	cmd := tempCommand(map[string]string{"sda": "10-20", "sdb": "1-2) rm -rf /;;", "sd;x": "1-2"})
	if !strings.Contains(cmd, "sda:10-20)") || strings.Contains(cmd, "rm -rf") || strings.Contains(cmd, "sd;x") {
		t.Fatal(cmd)
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		if out, err := exec.Command(sh, "-n", "-c", cmd).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	io := parseIO("@@io sda 11-20\n@@smart sda\nx\n@@io bad;name 1-2\n@@idle sdb")
	if len(io) != 1 || io["sda"] != "11-20" {
		t.Fatalf("%v", io)
	}
	h := parseHealth("@@io sda 11-20\n@@smart sda\nDevice Model: WDC\nSerial Number:    WD-1\nSMART overall-health self-assessment test result: PASSED\n194 Temperature_Celsius     0x0022   114   101   000    Old_age   Always       -       56 (Min/Max 20/57)\n@@idle sdb\n")
	if len(h.Drives) != 1 || h.Drives[0].Temp != 56 || h.Drives[0].Serial != "WD-1" {
		t.Fatalf("%+v", h.Drives)
	}
}

func TestUpdateNotes(t *testing.T) {
	h := Host{ID: "nas", Name: "nas"}
	p := func(n, sec int, dsm string) *Probe { return &Probe{Updates: n, Security: sec, DSMUpdate: dsm} }
	for i, c := range []struct {
		prev, now *Probe
		checked   bool
		h         Host
		want      string
	}{
		{p(0, 0, ""), p(5, 0, ""), false, h, ""}, // erste Zählung eines neuen Servers
		{p(0, 0, ""), p(5, 2, ""), true, h, "updates_new"},
		{p(5, 2, ""), p(7, 2, ""), true, h, ""},
		{p(5, 2, ""), p(6, 3, ""), true, h, "updates_new"},
		{p(5, 2, ""), p(0, 0, ""), true, h, ""},
		{p(0, 0, ""), p(0, 0, "7.3"), true, h, "dsm_new"},
		{p(0, 0, "7.3"), p(0, 0, "7.3"), true, h, ""},
		{p(0, 0, ""), p(5, 2, ""), true, Host{Alerts: &Alerts{UpdatesOff: true}}, ""},
		{p(0, 0, ""), p(5, 2, ""), true, Host{Updates: UpdatePlan{Auto: true}}, ""}, // spielt sie selbst ein
	} {
		var got []string
		for _, n := range updateNotes(c.h, c.prev, c.now, c.checked) {
			got = append(got, n.Kind)
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%d: %v, want %q", i, got, c.want)
		}
	}
}

// Alle übernehmen lässt die eigenen Grenzen einzelner Laufwerke anderer Server stehen.
func TestAlertsForAllKeepDriveLimits(t *testing.T) {
	s := &hostStore{path: t.TempDir() + "/hosts.json", hosts: []Host{{ID: "a"}, {ID: "b", Alerts: &Alerts{Minutes: 15, Drives: map[string]int{"B1": 65}}}}}
	if err := s.setAlerts("a", Alerts{Minutes: 20, Drives: map[string]int{"A1": 60}}, true); err != nil {
		t.Fatal(err)
	}
	b, _ := s.get("b")
	if b.Alerts.Minutes != 20 || len(b.Alerts.Drives) != 1 || b.Alerts.Drives["B1"] != 65 {
		t.Fatalf("%+v", b.Alerts)
	}
}

// Ein kühles Laufwerk ohne Arbeit bleibt in Ruhe, ein warmes wird immer gefragt.
func TestCoolIO(t *testing.T) {
	st := Status{DriveIO: map[string]string{"sda": "1-2", "sdb": "3-4", "nvme0n1": "5-6"},
		Health: &Health{Drives: []Drive{{Dev: "sda", Temp: 34}, {Dev: "sdb", Temp: 50}, {Dev: "nvme0n1", Temp: 50}, {Dev: "sdc", Temp: 30}}}}
	got := coolIO(Alerts{}.filled(), st)
	if len(got) != 2 || got["sda"] == "" || got["nvme0n1"] == "" {
		t.Fatalf("%v", got)
	}
}

// Das Skript selbst, gegen ein nachgebautes smartctl.
func TestTempCommandRuns(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(dir+p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"sda", "sdb", "loop0"} {
		write("/sys/block/"+d+"/stat", "   100  0 0 0   200 0 0 0 0 0 0\n")
		write("/dev/"+d, "")
	}
	write("/bin/smartctl", "#!/bin/sh\nfor x; do d=$x; done\necho \"Device Model: $d\"\necho 'SMART overall-health self-assessment test result: PASSED'\necho '194 Temperature_Celsius 0x0022 114 101 000 Old_age Always - 41'\n")
	cmd := strings.NewReplacer("/sys/block/", dir+"/sys/block/", "/dev/$d", dir+"/dev/$d").Replace(tempCommand(map[string]string{"sdb": "100-200"}))
	c := exec.Command("sh", "-c", cmd)
	c.Env = []string{"PATH=" + dir + "/bin:/usr/bin:/bin"}
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	h, io := parseHealth(string(out)), parseIO(string(out))
	if len(h.Drives) != 1 || h.Drives[0].Dev != "sda" || h.Drives[0].Temp != 41 || len(io) != 1 || io["sda"] != "100-200" {
		t.Fatalf("%s\n%+v %v", out, h.Drives, io)
	}
}
