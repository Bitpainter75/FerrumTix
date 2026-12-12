package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	s := openHistory(dir)
	start := time.Unix(1_790_000_000, 0)
	now := start
	// 40 Tage je Minute; ab Tag 20 eine zweite Platte.
	for i := range 40 * 1440 {
		now = start.Add(time.Duration(i) * time.Minute)
		m := measures{"cpu": float64(i % 100), "disk:/": 50}
		if i >= 20*1440 {
			m["disk:/data"] = 80
		}
		s.add("nas", now, m)
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s = openHistory(dir) // aus der Datei
	for name, want := range map[string]int{"day": 288, "week": 336, "month": 360, "year": 365} {
		v, ok := s.view("nas", now, name)
		if !ok || v.Count != want || len(v.Series["cpu"]) != want {
			t.Fatalf("%s: %v %d %d", name, ok, v.Count, len(v.Series["cpu"]))
		}
		last := v.Series["disk:/"][want-1]
		if last == nil || *last != 50 {
			t.Fatalf("%s: last %v", name, last)
		}
		n := 0
		for _, x := range v.Series["cpu"] {
			if x != nil {
				n++
				if *x < 0 || *x > 99 {
					t.Fatalf("%s: %v", name, *x)
				}
			}
		}
		if name == "day" && n < 287 || name == "year" && (n < 40 || n > 42) {
			t.Fatalf("%s: %d points", name, n)
		}
	}
	if v, _ := s.view("nas", now, "month"); v.Series["disk:/data"][0] != nil {
		t.Fatal("value before the disk existed")
	}
	for i, l := range s.of("nas").Levels {
		if len(l.Times) > historyLevels[i].keep+60 {
			t.Fatalf("level %d keeps %d", i, len(l.Times))
		}
	}
	if _, ok := s.view("nas", now, "century"); ok {
		t.Fatal("unknown range")
	}
	s.forget("nas")
	if v, _ := openHistory(dir).view("nas", now, "day"); len(v.Series) != 0 {
		t.Fatal("not forgotten")
	}
}

func TestCounters(t *testing.T) {
	t0 := time.Unix(1000, 0)
	a := parseProbe("cpustat=1000|800\nnet=eth0|5000|1000\n").raw
	b := parseProbe("cpustat=2000|1550\nnet=eth0|65000|7000\n").raw
	a.at, b.at = t0, t0.Add(time.Minute)
	cpu, rx, tx := b.since(a)
	if cpu != 25 || rx != 1000 || tx != 100 {
		t.Fatal(cpu, rx, tx)
	}
	// Nach einem Neustart zählt alles von vorn.
	if cpu, rx, _ := a.since(b); !math.IsNaN(cpu) || !math.IsNaN(rx) {
		t.Fatal("negative", cpu, rx)
	}
	if cpu, _, _ := b.since(counters{}); !math.IsNaN(cpu) {
		t.Fatal("first", cpu)
	}
}

func kinds(n []ferrumnix.Note) string {
	k := []string{}
	for _, x := range n {
		k = append(k, x.Kind)
	}
	return strings.Join(k, ",")
}

func TestEvaluate(t *testing.T) {
	now := time.Unix(1_790_000_000, 0)
	h := Host{ID: "nas", Name: "NAS", Alerts: &Alerts{Down: true, Disk: 80, CPU: 90, Minutes: 5, Services: true, Health: true}}
	hot, cool := 95.0, 10.0
	st := Status{Online: true, LastOnline: now, Probe: &Probe{CPUPct: &hot, Disks: []Disk{{Mount: "/", Total: 100, Used: 85}}, Failed: []string{"a.service"}}}
	if k := kinds(evaluate(h, &st, false, now)); k != "disk_full,service_failed" {
		t.Fatal(k)
	}
	if k := kinds(evaluate(h, &st, false, now.Add(4*time.Minute))); k != "" {
		t.Fatal("too early or again:", k)
	}
	if k := kinds(evaluate(h, &st, false, now.Add(5*time.Minute))); k != "cpu_high" {
		t.Fatal(k)
	}
	if k := kinds(evaluate(h, &st, false, now.Add(6*time.Minute))); k != "" {
		t.Fatal("again:", k)
	}
	st.Probe = &Probe{CPUPct: &cool}
	evaluate(h, &st, false, now)
	st.Probe = &Probe{CPUPct: &hot}
	evaluate(h, &st, false, now)
	if k := kinds(evaluate(h, &st, false, now.Add(time.Hour))); k != "cpu_high" {
		t.Fatal("not again after a pause:", k)
	}

	// Ausfall erst nach zwei vergeblichen Abfragen, nicht nach einem gewollten Neustart.
	st.Online = false
	if k := kinds(evaluate(h, &st, true, now)); k != "" {
		t.Fatal(k)
	}
	// Bei geöffneter Seite kommen die Abfragen schneller: zwei Fehlschläge in 30 Sekunden genügen nicht.
	if k := kinds(evaluate(h, &st, true, now.Add(30*time.Second))); k != "" {
		t.Fatal("too early:", k)
	}
	if k := kinds(evaluate(h, &st, true, now.Add(time.Minute))) + "|" + kinds(evaluate(h, &st, true, now.Add(2*time.Minute))); k != "host_down|" {
		t.Fatal(k)
	}
	st.Online = true
	if k := kinds(evaluate(h, &st, false, now)); k != "host_up" {
		t.Fatal(k)
	}
	st.Online, st.QuietUntil = false, now.Add(time.Minute)
	evaluate(h, &st, true, now)
	if k := kinds(evaluate(h, &st, true, now)); k != "" {
		t.Fatal("while restarting:", k)
	}
	if k := kinds(evaluate(h, &st, true, now.Add(2*time.Minute))); k != "host_down" {
		t.Fatal("not back after the restart:", k)
	}
	// Hier heruntergefahren: antwortet kurz noch, dann kein Ausfall, auch nach Tagen nicht.
	off := Status{Online: true, LastOnline: now, Off: now}
	evaluate(h, &off, false, now.Add(5*time.Second))
	off.Online = false
	for _, d := range []time.Duration{time.Minute, 2 * time.Minute, 72 * time.Hour} {
		if k := kinds(evaluate(h, &off, true, now.Add(d))); k != "" || off.Off.IsZero() {
			t.Fatal("switched off on purpose:", k)
		}
	}
	off.Online = true
	if k := kinds(evaluate(h, &off, false, now.Add(73*time.Hour))); k != "" || !off.Off.IsZero() {
		t.Fatal("back on:", k, off.Off)
	}
	off.Online = false
	evaluate(h, &off, true, now.Add(74*time.Hour))
	if k := kinds(evaluate(h, &off, true, now.Add(75*time.Hour))); k != "host_down" {
		t.Fatal("a later outage:", k)
	}
	never := Status{}
	evaluate(h, &never, true, now)
	if k := kinds(evaluate(h, &never, true, now)); k != "" {
		t.Fatal("never online:", k)
	}
	// Die Vorgabe meldet weder CPU noch Speicher.
	st = Status{Online: true, Probe: &Probe{CPUPct: &hot, MemTotal: 100}}
	evaluate(Host{}, &st, false, now)
	if k := kinds(evaluate(Host{}, &st, false, now.Add(time.Hour))); k != "" {
		t.Fatal(k)
	}
	if (Alerts{Disk: 40, Minutes: 5}).valid() || (Alerts{Minutes: 0}).valid() || !defaultAlerts.valid() {
		t.Fatal("valid")
	}
}

const sampleHealth = `@@smart sda
Device Model:     WDC WD40EFRX-68N32N0
SMART overall-health self-assessment test result: PASSED
ID# ATTRIBUTE_NAME          FLAG     VALUE WORST THRESH TYPE      UPDATED  WHEN_FAILED RAW_VALUE
  5 Reallocated_Sector_Ct   0x0033   200   200   140    Pre-fail  Always       -       0
  9 Power_On_Hours          0x0032   048   048   000    Old_age   Always       -       38311
194 Temperature_Celsius     0x0022   114   101   000    Old_age   Always       -       36 (Min/Max 20/49)
197 Current_Pending_Sector  0x0032   200   200   000    Old_age   Always       -       8
198 Offline_Uncorrectable   0x0030   100   253   000    Old_age   Offline      -       0
@@smart sdb
Device is in STANDBY mode, exit(2)
@@smart sdc
Product:              Virtual disk
SMART support is:     Unavailable - device lacks SMART capability.
@@smart nvme0n1
Model Number:                       Samsung SSD 970 EVO Plus 250GB
SMART overall-health self-assessment test result: PASSED
Critical Warning:                   0x00
Temperature:                        38 Celsius
Percentage Used:                    3%
Power On Hours:                     12,345
Media and Data Integrity Errors:    0
@@zfs
  pool: rpool
 state: ONLINE
  scan: scrub repaired 0B in 00:12:33 with 0 errors on Sun Dec 13 00:36:34 2026
errors: No known data errors

  pool: tank
 state: ONLINE
errors: 3 data errors, use '-v' for a list
@@btrfs /
[/dev/sdd2].write_io_errs    0
[/dev/sdd2].corruption_errs  2
`

func TestHealth(t *testing.T) {
	h := parseHealth(sampleHealth)
	if len(h.Drives) != 3 || len(h.Pools) != 3 || h.NoSmart {
		t.Fatalf("%+v", h)
	}
	a, sleep, n := h.Drives[0], h.Drives[1], h.Drives[2]
	if a.State != "warning" || a.Pending != 8 || a.Temp != 36 || a.Hours != 38311 || a.Model != "WDC WD40EFRX-68N32N0" {
		t.Fatalf("%+v", a)
	}
	if sleep.State != "standby" || n.State != "ok" || n.Hours != 12345 || n.Wear != 3 || n.Temp != 38 {
		t.Fatalf("%+v %+v", sleep, n)
	}
	if p := h.Pools; !p[0].OK || p[0].Detail == "" || p[1].OK || p[1].Errors != 3 || p[2].Errors != 2 || p[2].OK {
		t.Fatalf("%+v", p)
	}
	if h.level() != "warning" {
		t.Fatal(h.level())
	}
	host := Host{ID: "nas", Name: "NAS"}
	if k := kinds(healthNotes(host, nil, h)); k != "disk_errors,pool_errors,pool_errors" {
		t.Fatal(k)
	}
	if k := kinds(healthNotes(host, &h, h)); k != "" {
		t.Fatal("again", k)
	}
	// Eine schlafende Platte behält ihre Werte, eine ausgefallene meldet sich.
	prev := Health{Drives: []Drive{{Dev: "sdb", Model: "X", State: "ok", Temp: 30}}}
	h.keepSleeping(&prev)
	if h.Drives[1].Temp != 30 {
		t.Fatalf("%+v", h.Drives[1])
	}
	bad := parseHealth(strings.Replace(sampleHealth, "PASSED", "FAILED!", 1))
	if bad.level() != "error" || kinds(healthNotes(host, &h, bad)) != "disk_failing" {
		t.Fatal(bad.level(), kinds(healthNotes(host, &h, bad)))
	}
	if !parseHealth("@@nosmart\n").NoSmart {
		t.Fatal("nosmart")
	}
}
