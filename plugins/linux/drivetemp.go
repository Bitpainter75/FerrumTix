package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Temperatur der Laufwerke: ein Hinweis, wenn eines eine Weile zu heiß ist. Gelesen wird alle 15
// Minuten mit smartctl, also nur, wo das Plugin root werden kann. Schlafende Platten bleiben unberührt
// und ebenso kühle, die seit dem letzten Mal nichts getan haben: manche fingen durch die Frage ihre
// Wartezeit bis zum Schlafen von vorn an. Ein Laufwerk nahe der Grenze wird immer gefragt.

const (
	tempsEvery = 15 * time.Minute
	// tempsGap: liegt die letzte Messung länger zurück, zählt die Zeit über der Grenze neu.
	tempsGap = time.Hour
	// tempCool: so weit unter die Grenze muss ein Laufwerk fallen, ehe es wieder meldet.
	tempCool = 3
	// tempNear: ab so wenig unter der Grenze wird ein Laufwerk auch ohne Arbeit gefragt.
	tempNear = 8

	defaultHotHDD     = 55
	defaultHotNVMe    = 70
	defaultHotMinutes = 30

	minHot, maxHot = 30, 110
	maxDriveLimits = 200
)

func (d Drive) nvme() bool { return strings.HasPrefix(d.Dev, "nvme") }

// key erkennt ein Laufwerk auch nach einem Neustart wieder, wenn sich sda und sdb vertauschen: die
// Seriennummer, sonst Name und Modell.
func (d Drive) key() string {
	if d.Serial != "" {
		return d.Serial
	}
	return d.Dev + "|" + d.Model
}

// hotLimit ist die Grenze für ein Laufwerk: die eigene, sonst die seiner Art.
func (a Alerts) hotLimit(d Drive) int {
	if v := a.Drives[d.key()]; v > 0 {
		return v
	}
	if d.nvme() {
		return a.HotNVMe
	}
	return a.HotHDD
}

// tempCommand liest wie healthCommand die Laufwerke, überspringt aber die, deren Zähler für Lesen und
// Schreiben noch auf dem Stand von io stehen.
func tempCommand(io map[string]string) string {
	var skip strings.Builder
	for _, d := range slices.Sorted(maps.Keys(io)) {
		if validDriveIO(d, io[d]) {
			fmt.Fprintf(&skip, "%s:%s) echo \"@@idle $d\"; continue;; ", d, io[d])
		}
	}
	return `# ferrumtix:temps
command -v smartctl >/dev/null 2>&1 || exit 0
for b in /sys/block/*; do
  d=${b##*/}
  case $d in loop*|ram*|zram*|zd*|rbd*|nbd*|sr*|fd*|md*|dm-*|synoboot*|mmcblk*boot*) continue;; esac
  [ -e "/dev/$d" ] || continue
  set -- $(cat "$b/stat" 2>/dev/null); io=$1-$5
  case $d:$io in ` + skip.String() + `*) ;; esac
  echo "@@io $d $io"
  echo "@@smart $d"; smartctl -n standby -i -H -A "/dev/$d" 2>/dev/null </dev/null
done
true`
}

// validDriveIO: beides kommt vom Gerät und geht in einen Befehl zurück, also nur genau diese Form.
func validDriveIO(dev, io string) bool {
	r, w, ok := strings.Cut(io, "-")
	digits := func(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }
	return ok && digits(r) && digits(w) && dev != "" && strings.Trim(dev, "abcdefghijklmnopqrstuvwxyz0123456789") == ""
}

// parseIO liest die Zähler aus der Ausgabe von tempCommand.
func parseIO(out string) map[string]string {
	res := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 3 && f[0] == "@@io" && validDriveIO(f[1], f[2]) {
			res[f[1]] = f[2]
		}
	}
	return res
}

// coolIO sind die Zähler der Laufwerke, die ohne Arbeit übersprungen werden dürfen.
func coolIO(a Alerts, st Status) map[string]string {
	res := map[string]string{}
	for _, d := range st.Health.Drives {
		if io := st.DriveIO[d.Dev]; io != "" && d.Temp > 0 && d.Temp < a.hotLimit(d)-tempNear {
			res[d.Dev] = io
		}
	}
	return res
}

// maybeTemps liest im Hintergrund die Temperaturen, wenn es fällig ist. Laufwerke kennt das Plugin
// erst nach der ersten Prüfung ihrer Gesundheit.
func (m *monitor) maybeTemps(h Host) {
	st := m.get(h.ID)
	if !st.Online || h.alerts().HotOff || st.Health == nil || len(st.Health.Drives) == 0 || !canRoot(h, st) ||
		m.now().Sub(st.TempsTried) < tempsEvery {
		return
	}
	lock := m.hostLock(h.ID)
	if !lock.TryLock() {
		return
	}
	go func() {
		defer lock.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := m.checkTemps(ctx, h); err != nil {
			m.log.Info("temperatures not read", "host", h.ID, "error", err)
		}
	}()
}

// checkTemps liest die Temperaturen der Laufwerke, die seit dem letzten Mal gearbeitet haben. Der
// Aufrufer hält hostLock.
func (m *monitor) checkTemps(ctx context.Context, h Host) error {
	before := m.get(h.ID)
	if before.Health == nil {
		return nil
	}
	now := m.now()
	out, err := func() (string, error) {
		s, err := m.open(ctx, h)
		if err != nil {
			return "", err
		}
		defer s.Close()
		out, err := s.root(ctx, tempCommand(coolIO(h.alerts(), before)))
		if errors.Is(err, errNoSudo) {
			m.setNoSudo(h.ID, true)
		}
		return out, err
	}()
	m.mu.Lock()
	st, ok := m.status[h.ID]
	if !ok {
		m.mu.Unlock()
		return err
	}
	var notes []ferrumnix.Note
	if err == nil && st.Health != nil {
		io := maps.Clone(st.DriveIO)
		if io == nil {
			io = map[string]string{}
		}
		maps.Copy(io, parseIO(out))
		st.DriveIO = io
		fresh := parseHealth(out)
		// Nur die Temperaturen übernehmen: neue Fehler meldet die Prüfung der Gesundheit.
		health := *st.Health
		health.Drives = slices.Clone(health.Drives)
		var read []Drive
		for i, d := range health.Drives {
			for _, f := range fresh.Drives {
				same := f.Dev == d.Dev && f.Model == d.Model && (d.Serial == "" || f.Serial == d.Serial)
				if same && f.State != "standby" && f.Temp > 0 {
					health.Drives[i].Temp, health.Drives[i].Serial = f.Temp, f.Serial
					read = append(read, f)
				}
			}
		}
		st.Health = &health
		if cur, ok := m.hosts.get(h.ID); ok {
			h.Alerts = cur.Alerts
		}
		notes = watchTemps(h, &st, read, now)
	}
	st.TempsTried = now
	m.status[h.ID] = st
	m.saveLocked()
	m.mu.Unlock()
	m.send(ctx, notes)
	return err
}

// watchTemps vergleicht gemessene Temperaturen mit den Grenzen und liefert die fälligen Hinweise. Ein
// Laufwerk meldet sich einmal, nachdem es lang genug an oder über der Grenze lag, und erst
// wieder, nachdem es deutlich darunter war.
func watchTemps(h Host, st *Status, drives []Drive, now time.Time) []ferrumnix.Note {
	a := h.alerts()
	// Eine neue Map, weil andere die bisherige gerade lesen können. Laufwerke ohne Messung in dieser
	// Runde (eingeschlafen) fallen heraus, ihre Zeit zählt danach neu.
	since, before := map[string]time.Time{}, st.HotSince
	if now.Sub(st.TempsRead) > tempsGap {
		before = nil
	}
	var notes []ferrumnix.Note
	for _, d := range drives {
		if d.Temp <= 0 {
			continue
		}
		key, limit := d.key(), a.hotLimit(d)
		if a.HotOff || d.Temp < limit {
			if a.HotOff || d.Temp <= limit-tempCool {
				st.NotifiedHot = without(st.NotifiedHot, key)
			}
			continue
		}
		if since[key] = now; !before[key].IsZero() {
			since[key] = before[key]
		}
		minutes := int(now.Sub(since[key]) / time.Minute)
		if minutes < a.HotMinutes || contains(st.NotifiedHot, key) {
			continue
		}
		st.NotifiedHot = append(slices.Clone(st.NotifiedHot), key)
		name := d.Dev
		if d.Model != "" {
			name += " (" + d.Model + ")"
		}
		notes = append(notes, ferrumnix.Note{Kind: "drive_hot", Link: "hosts/" + h.ID + "/hardware", Admins: true, Vars: map[string]string{
			"host": h.Name, "disk": name, "temp": strconv.Itoa(d.Temp), "limit": strconv.Itoa(limit), "minutes": strconv.Itoa(minutes)}})
	}
	st.HotSince, st.TempsRead = since, now
	return notes
}
