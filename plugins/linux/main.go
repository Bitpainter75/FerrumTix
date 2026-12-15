// Plugin "linux" für FerrumNix: prüft Linux-Geräte per SSH (Erreichbarkeit, Last, Speicher,
// Platten, offene Updates, Neustart nötig, fehlgeschlagene Dienste), meldet Ausfälle und volle
// Platten als Hinweis, zeigt je Gerät eine Kachel in der Übersicht und spielt auf Wunsch Updates
// ein oder startet ein Gerät neu. Hardware, Prozesse und Dienste liest es auf Abruf. Findet es auf
// einem Gerät Docker, Proxmox VE oder Synology DSM, kommen deren Bereiche dazu (docker.go,
// proxmox.go, dsm.go). Auf den Geräten wird nichts installiert.
//
// Umgebung: FERRUMTIX_LISTEN (Vorgabe :8080), FERRUMTIX_DATA (Vorgabe /data), FERRUMNIX_URL
// (Adresse von FerrumNix im internen Netz, Vorgabe http://ferrumnix:8080).
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// version setzt der Bau (-ldflags "-X main.version=...").
var version = "0.1.0"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func manifest() ferrumnix.Manifest {
	return ferrumnix.Manifest{
		API:     1,
		ID:      "linux",
		Version: version,
		// In FerrumNix heißt das Plugin nach dem, was es tut (Patrick, 2026-12-15); FerrumTix ist nur der
		// Name von Repository und Image. Die ID bleibt "linux": an ihr hängen Kopplung, Zugänge und
		// Kacheln vorhandener Installationen.
		Name:      ferrumnix.Text{"en": "Servers", "de": "Server"},
		Icon:      "server",
		AdminOnly: true,
		Networks:  "home",
		Permissions: ferrumnix.Permissions{
			Secrets: []ferrumnix.Secret{
				{Name: "ssh", Type: "ssh-key", Label: ferrumnix.Text{"en": "SSH key", "de": "SSH-Schlüssel"}},
				{Name: "password", Type: "password", Label: ferrumnix.Text{"en": "Password", "de": "Kennwort"}},
			},
			Notify: true,
			// Server im Heimnetz und außerhalb (etwa ein gemieteter Server im Internet).
			Outbound: []string{"home", "internet"},
		},
		Nav:   []ferrumnix.NavEntry{{Path: "", Label: ferrumnix.Text{"en": "Servers", "de": "Server"}, Icon: "server"}},
		Tiles: []ferrumnix.Tile{{ID: "server", Kind: "facts", PerDevice: true, Label: ferrumnix.Text{"en": "Server", "de": "Server"}}},
		Jobs: []ferrumnix.JobSpec{{ID: "refresh", Every: "1m", Live: "30s", Label: ferrumnix.Text{"en": "Check servers", "de": "Server prüfen"}},
			{ID: "history", Every: "10m", Label: ferrumnix.Text{"en": "Save measurements", "de": "Messwerte speichern"}}},
		Notifications: map[string]ferrumnix.Text{
			"host_down":           {"en": "{host} is not reachable", "de": "{host} ist nicht erreichbar"},
			"host_up":             {"en": "{host} is reachable again", "de": "{host} ist wieder erreichbar"},
			"disk_full":           {"en": "{host}: {mount} is {pct} % full", "de": "{host}: {mount} ist zu {pct} % voll"},
			"images_new":          {"en": "{host}: new images for {names}", "de": "{host}: neue Images für {names}"},
			"container_stopped":   {"en": "{host}: containers no longer running: {names}", "de": "{host}: Container ausgefallen: {names}"},
			"container_unhealthy": {"en": "{host}: containers not healthy: {names}", "de": "{host}: Container nicht gesund: {names}"},
			"container_loop":      {"en": "{host}: containers keep restarting: {names}", "de": "{host}: Container starten ständig neu: {names}"},
			"container_ok":        {"en": "{host}: containers running normally again: {names}", "de": "{host}: Container laufen wieder: {names}"},
			"project_updated":     {"en": "{host}: projects updated: {names}", "de": "{host}: Projekte aktualisiert: {names}"},
			"project_failed":      {"en": "{host}: update of projects failed: {names}", "de": "{host}: Aktualisierung von Projekten fehlgeschlagen: {names}"},
			"auto_updated":        {"en": "{host}: {count} updates installed automatically", "de": "{host}: {count} Updates automatisch eingespielt"},
			"auto_failed":         {"en": "{host}: automatic updates failed", "de": "{host}: automatische Updates fehlgeschlagen"},
			"service_failed":      {"en": "{host}: failed services: {units}", "de": "{host}: fehlgeschlagene Dienste: {units}"},
			"cpu_high":            {"en": "{host}: CPU at {pct} % for {minutes} minutes", "de": "{host}: CPU seit {minutes} Minuten bei {pct} %"},
			"memory_high":         {"en": "{host}: memory at {pct} % for {minutes} minutes", "de": "{host}: Speicher seit {minutes} Minuten zu {pct} % belegt"},
			"disk_failing":        {"en": "{host}: drive {disk} fails its self-check, replace it", "de": "{host}: Laufwerk {disk} besteht die Selbstprüfung nicht mehr, bitte ersetzen"},
			"disk_errors":         {"en": "{host}: drive {disk} reports new errors ({count})", "de": "{host}: Laufwerk {disk} meldet neue Fehler ({count})"},
			"pool_errors":         {"en": "{host}: {pool} reports data errors ({count})", "de": "{host}: {pool} meldet Datenfehler ({count})"},
			"drive_hot":           {"en": "{host}: drive {disk} at {temp} °C for {minutes} minutes (limit {limit} °C)", "de": "{host}: Laufwerk {disk} seit {minutes} Minuten bei {temp} °C (Grenze {limit} °C)"},
			"updates_new":         {"en": "{host}: {count} updates available, {security} of them for security", "de": "{host}: {count} Updates verfügbar, davon {security} für die Sicherheit"},
			"dsm_new":             {"en": "{host}: new version of DSM available: {version}", "de": "{host}: neue Fassung von DSM verfügbar: {version}"},
			"raid_degraded":       {"en": "{host}: array {name} is degraded ({state})", "de": "{host}: Verbund {name} ist beeinträchtigt ({state})"},
		},
		// Bezeichnungen für die Auswahl unter Einstellungen, Benachrichtigungen.
		NotificationKinds: map[string]ferrumnix.NotificationKind{
			"drive_hot":           {Level: "warning", Label: ferrumnix.Text{"en": "Drive too hot", "de": "Laufwerk zu heiß"}},
			"updates_new":         {Level: "info", Label: ferrumnix.Text{"en": "Updates available", "de": "Updates verfügbar"}},
			"dsm_new":             {Level: "info", Label: ferrumnix.Text{"en": "New version of DSM", "de": "Neue Fassung von DSM"}},
			"host_down":           {Level: "failure", Label: ferrumnix.Text{"en": "Server not reachable", "de": "Server nicht erreichbar"}},
			"host_up":             {Level: "success", Label: ferrumnix.Text{"en": "Server reachable again", "de": "Server wieder erreichbar"}},
			"disk_full":           {Level: "warning", Label: ferrumnix.Text{"en": "Disk almost full", "de": "Platte fast voll"}},
			"images_new":          {Level: "info", Label: ferrumnix.Text{"en": "New container images", "de": "Neue Images für Container"}},
			"container_stopped":   {Level: "failure", Label: ferrumnix.Text{"en": "Container no longer running", "de": "Container ausgefallen"}},
			"container_unhealthy": {Level: "warning", Label: ferrumnix.Text{"en": "Container not healthy", "de": "Container nicht gesund"}},
			"container_loop":      {Level: "failure", Label: ferrumnix.Text{"en": "Container keeps restarting", "de": "Container startet ständig neu"}},
			"container_ok":        {Level: "success", Label: ferrumnix.Text{"en": "Container running normally again", "de": "Container läuft wieder"}},
			"project_updated":     {Level: "success", Label: ferrumnix.Text{"en": "Project updated", "de": "Projekt aktualisiert"}},
			"project_failed":      {Level: "failure", Label: ferrumnix.Text{"en": "Update of a project failed", "de": "Aktualisierung eines Projekts fehlgeschlagen"}},
			"auto_updated":        {Level: "success", Label: ferrumnix.Text{"en": "Automatic updates installed", "de": "Automatische Updates eingespielt"}},
			"auto_failed":         {Level: "failure", Label: ferrumnix.Text{"en": "Automatic updates failed", "de": "Automatische Updates fehlgeschlagen"}},
			"service_failed":      {Level: "failure", Label: ferrumnix.Text{"en": "Service failed", "de": "Dienst fehlgeschlagen"}},
			"cpu_high":            {Level: "warning", Label: ferrumnix.Text{"en": "CPU busy for a long time", "de": "CPU lange ausgelastet"}},
			"memory_high":         {Level: "warning", Label: ferrumnix.Text{"en": "Memory almost full for a long time", "de": "Speicher lange fast voll"}},
			"disk_failing":        {Level: "failure", Label: ferrumnix.Text{"en": "Drive fails its self-check", "de": "Laufwerk besteht Selbstprüfung nicht"}},
			"disk_errors":         {Level: "warning", Label: ferrumnix.Text{"en": "Drive reports errors", "de": "Laufwerk meldet Fehler"}},
			"pool_errors":         {Level: "failure", Label: ferrumnix.Text{"en": "Data errors on a pool", "de": "Datenfehler auf einem Verbund"}},
			"raid_degraded":       {Level: "failure", Label: ferrumnix.Text{"en": "Array degraded", "de": "Verbund beeinträchtigt"}},
		},
		TimeoutSec: 120,
		UI:         &ferrumnix.UI{Element: "ferrumtix-linux"},
	}
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := runPlugin(log); err != nil {
		log.Error("plugin stopped", "error", err)
		os.Exit(1)
	}
}

func runPlugin(log *slog.Logger) error {
	dir := env("FERRUMTIX_DATA", "/data")
	hosts, err := openHosts(dir)
	if err != nil {
		return err
	}
	var mon *monitor
	var a *api
	p, err := ferrumnix.New(ferrumnix.Options{
		Manifest: manifest(),
		DataDir:  dir,
		CoreURL:  env("FERRUMNIX_URL", "http://ferrumnix:8080"),
		UI:       uiModule(),
		Log:      log,
		Jobs: map[string]ferrumnix.JobFunc{
			"refresh": func(ctx context.Context) (string, error) { return mon.refreshAll(ctx) },
			"history": func(context.Context) (string, error) { return "", mon.history.save() },
		},
		API: lazyHandler(func() http.Handler { return a.Handler() }),
	})
	if err != nil {
		return err
	}
	mon = newMonitor(dir, hosts, p.Core, log)
	mon.audit = p.Core.Audit
	mon.done = p.Core.ActionDone
	a = &api{hosts: hosts, mon: mon, core: p.Core}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = p.ListenAndServe(ctx, env("FERRUMTIX_LISTEN", ":8080"))
	if serr := mon.history.save(); serr != nil {
		log.Warn("history not saved", "error", serr)
	}
	return err
}

// lazyHandler baut den Handler beim ersten Aufruf: die API braucht das Plugin (Rückkanal), das
// Plugin die API.
func lazyHandler(get func() http.Handler) http.Handler {
	var once sync.Once
	var h http.Handler
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { h = get() })
		h.ServeHTTP(w, r)
	})
}
