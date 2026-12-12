package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Jeder Server hat in der Übersicht von FerrumNix seine eigene Kachel ("server:<id>"). Was sie
// zeigt, steht am Gerät (Host.Tile); ob und wo ein Konto sie sieht, regelt die Übersicht selbst.

// TileConfig legt die Kachel eines Geräts fest. Ohne Fields gilt defaultTileFields.
type TileConfig struct {
	Hidden bool     `json:"hidden,omitempty"`
	Fields []string `json:"fields,omitzero"`
}

// tileFields sind die wählbaren Angaben in der Reihenfolge, in der die Kachel sie zeigt.
var tileFields = []string{"uptime", "cpu", "load", "memory", "swap", "disk", "disks", "raid", "health", "guests", "containers", "updates", "images", "reboot", "failed", "kernel", "address", "checked"}

var defaultTileFields = []string{"uptime", "load", "memory", "disk", "raid", "health", "guests", "containers", "updates", "reboot", "failed"}

func (c TileConfig) fields() []string {
	if c.Fields == nil {
		return defaultTileFields
	}
	return c.Fields
}

// normalize lässt nur bekannte Angaben, jede einmal und in fester Reihenfolge.
func (c TileConfig) normalize() TileConfig {
	if c.Fields == nil {
		return c
	}
	out := []string{}
	for _, f := range tileFields {
		if slices.Contains(c.Fields, f) {
			out = append(out, f)
		}
	}
	c.Fields = out
	return c
}

func txt(en, de string) ferrumnix.Text { return ferrumnix.Text{"en": en, "de": de} }
func plain(s string) ferrumnix.Text    { return ferrumnix.Text{"en": s} }

// pctState färbt eine Belegung wie die Seiten des Plugins.
func pctState(pct int) string {
	switch {
	case pct >= diskWarnPct:
		return "error"
	case pct >= 75:
		return "warning"
	}
	return "ok"
}

func gb(n int64) string {
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB", "TB"} {
		if f < 1000 || u == "TB" {
			if f < 10 && u != "B" {
				return fmt.Sprintf("%.1f %s", f, u)
			}
			return fmt.Sprintf("%.0f %s", f, u)
		}
		f /= 1024
	}
	return ""
}

func uptimeText(sec int64) ferrumnix.Text {
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	switch {
	case d > 0:
		return txt(fmt.Sprintf("%d d %d h", d, h), fmt.Sprintf("%d T %d Std", d, h))
	case h > 0:
		return txt(fmt.Sprintf("%d h %d min", h, m), fmt.Sprintf("%d Std %d Min", h, m))
	}
	return txt(fmt.Sprintf("%d min", m), fmt.Sprintf("%d Min", m))
}

// tileFacts baut die Kachel eines Geräts.
func tileFacts(h Host, st Status) ferrumnix.Facts {
	f := ferrumnix.Facts{Title: h.Name, State: st.level(h.alerts()), Link: "hosts/" + h.ID, Rows: []ferrumnix.FactRow{}}
	p := st.Probe
	if !st.Online || p == nil {
		f.Sub = txt("Not checked yet", "Noch nicht geprüft")
		if !st.Checked.IsZero() {
			f.Sub = txt("Not reachable", "Nicht erreichbar")
			if st.Error != "connect_failed" && st.Error != "timeout" {
				f.Sub = txt("Check failed: "+st.Error, "Prüfung fehlgeschlagen: "+st.Error)
			}
			if !st.LastOnline.IsZero() {
				f.Rows = append(f.Rows, ferrumnix.FactRow{Label: txt("Last seen", "Zuletzt gesehen"), Value: dateText(st.LastOnline)})
			}
		}
		return f
	}
	f.Sub = plain(p.OS)
	if p.PVE != "" {
		f.Sub = plain("Proxmox VE " + p.PVE)
	}
	add := func(label, value ferrumnix.Text, pct int, state string) {
		r := ferrumnix.FactRow{Label: label, Value: value, State: state}
		if pct >= 0 {
			r.Pct = &pct
		}
		f.Rows = append(f.Rows, r)
	}
	usage := func(label ferrumnix.Text, used, total int64) {
		if total <= 0 {
			return
		}
		pct := int(used * 100 / total)
		add(label, plain(fmt.Sprintf("%d %% / %s", pct, gb(total))), pct, pctState(pct))
	}
	for _, name := range h.Tile.fields() {
		switch name {
		case "uptime":
			add(txt("Up", "Läuft seit"), uptimeText(p.UptimeSec), -1, "")
		case "load":
			if len(p.Load) > 0 {
				state := ""
				if p.CPUs > 0 && p.Load[0] > float64(p.CPUs) {
					state = "warning"
				}
				add(txt("Load", "Last"), plain(fmt.Sprintf("%.2f / %d CPU", p.Load[0], p.CPUs)), -1, state)
			}
		case "cpu":
			if p.CPUPct != nil {
				pct := int(*p.CPUPct)
				add(txt("CPU", "CPU"), plain(fmt.Sprintf("%d %%", pct)), pct, pctState(pct))
			}
		case "memory":
			usage(txt("Memory", "Speicher"), p.MemTotal-p.MemAvail, p.MemTotal)
		case "swap":
			usage(txt("Swap", "Auslagerung"), p.SwapTotal-p.SwapFree, p.SwapTotal)
		case "disk", "disks":
			if name == "disk" && slices.Contains(h.Tile.fields(), "disks") {
				continue // alle Platten enthalten die vollste
			}
			list := p.Disks
			if name == "disk" && len(list) > 0 {
				list = []Disk{slices.MaxFunc(list, func(a, b Disk) int { return a.UsedPct() - b.UsedPct() })}
			}
			for _, d := range list {
				usage(plain(d.Mount), d.Used, d.Total)
			}
		case "raid":
			for _, r := range p.Raids {
				v, state := txt("healthy", "in Ordnung"), ""
				if !r.OK {
					v, state = txt("degraded ("+r.State+")", "beeinträchtigt ("+r.State+")"), "error"
				}
				add(plain(r.Name+" ("+r.Level+")"), v, -1, state)
			}
		case "health":
			// Nur Befunde; gesunde Laufwerke brauchen keine Zeile.
			if st.Health == nil {
				continue
			}
			for _, d := range st.Health.Drives {
				switch d.State {
				case "error":
					add(plain(d.Dev), txt("self-check failed", "Selbstprüfung fehlgeschlagen"), -1, "error")
				case "warning":
					add(plain(d.Dev), txt("errors or worn", "Fehler oder abgenutzt"), -1, "warning")
				}
			}
			for _, pool := range st.Health.Pools {
				if pool.Errors > 0 {
					add(plain(pool.Name), txt(fmt.Sprintf("%d errors", pool.Errors), fmt.Sprintf("%d Fehler", pool.Errors)), -1, "warning")
				}
			}
		case "guests":
			if p.GuestsTotal > 0 {
				add(txt("Guests", "Gäste"), txt(fmt.Sprintf("%d of %d running", p.GuestsUp, p.GuestsTotal), fmt.Sprintf("%d von %d laufen", p.GuestsUp, p.GuestsTotal)), -1, "")
			}
		case "containers":
			if p.ContainersTotal > 0 {
				state := ""
				bad := st.trouble()
				if len(bad) > 0 {
					state = "error"
				}
				add(txt("Containers", "Container"), txt(fmt.Sprintf("%d of %d running", p.ContainersUp, p.ContainersTotal), fmt.Sprintf("%d von %d laufen", p.ContainersUp, p.ContainersTotal)), -1, state)
				for _, b := range bad {
					add(plain(b.Name), map[string]ferrumnix.Text{"stopped": txt("stopped", "ausgefallen"), "unhealthy": txt("not healthy", "nicht gesund"), "loop": txt("keeps restarting", "startet ständig neu")}[b.Bad], -1, "error")
				}
			}
		case "updates":
			if p.DSMUpdate != "" {
				add(plain("Updates"), plain(p.DSMUpdate), -1, "warning")
				continue
			}
			v, state := txt("none", "keine"), ""
			if p.Updates > 0 {
				v = plain(strconv.Itoa(p.Updates))
			}
			if p.Security > 0 {
				v, state = txt(fmt.Sprintf("%d, %d security", p.Updates, p.Security), fmt.Sprintf("%d, davon %d Sicherheit", p.Updates, p.Security)), "warning"
			}
			add(plain("Updates"), v, -1, state)
		case "images":
			if n := len(st.Images.outdated()); n > 0 {
				add(txt("New images", "Neue Images"), plain(strconv.Itoa(n)), -1, "")
			}
		case "reboot":
			if p.Reboot {
				add(txt("Restart", "Neustart"), txt("needed", "nötig"), -1, "warning")
			}
		case "failed":
			if len(p.Failed) > 0 {
				add(txt("Failed services", "Fehlgeschlagene Dienste"), plain(strings.Join(p.Failed, ", ")), -1, "error")
			}
		case "kernel":
			add(plain("Kernel"), plain(p.Kernel), -1, "")
		case "address":
			add(txt("Address", "Adresse"), plain(h.Address), -1, "")
		case "checked":
			add(txt("Checked", "Geprüft"), dateText(st.Checked), -1, "")
		}
	}
	return f
}

func dateText(t time.Time) ferrumnix.Text {
	t = t.Local()
	return txt(t.Format("2006-01-02 15:04"), t.Format("02.01.2006 15:04"))
}

func tileName(id string) string { return "server:" + id }

// publishTile meldet die Kachel eines Geräts bzw. nimmt sie weg, wenn es keine haben soll.
func (m *monitor) publishTile(ctx context.Context, h Host) error {
	// Der Stand in der Liste zählt: h kann aus der Zeit vor einer Änderung stammen.
	now, ok := m.hosts.get(h.ID)
	if !ok || now.Disabled || now.Tile.Hidden {
		return m.core.DeleteTile(ctx, tileName(h.ID))
	}
	return m.core.SetTile(ctx, tileName(h.ID), tileFacts(now, m.get(h.ID)))
}
