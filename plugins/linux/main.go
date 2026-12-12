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
	_ "embed"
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

//go:embed ui/plugin.js
var uiModule []byte

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func manifest() ferrumnix.Manifest {
	return ferrumnix.Manifest{
		API:       1,
		ID:        "linux",
		Version:   version,
		Name:      ferrumnix.Text{"en": "Linux servers", "de": "Linux-Server"},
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
		Jobs:  []ferrumnix.JobSpec{{ID: "refresh", Every: "1m", Label: ferrumnix.Text{"en": "Check servers", "de": "Server prüfen"}}},
		Notifications: map[string]ferrumnix.Text{
			"host_down":     {"en": "{host} is not reachable", "de": "{host} ist nicht erreichbar"},
			"host_up":       {"en": "{host} is reachable again", "de": "{host} ist wieder erreichbar"},
			"disk_full":     {"en": "{host}: {mount} is {pct} % full", "de": "{host}: {mount} ist zu {pct} % voll"},
			"raid_degraded": {"en": "{host}: array {name} is degraded ({state})", "de": "{host}: Verbund {name} ist beeinträchtigt ({state})"},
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
		UI:       uiModule,
		Log:      log,
		Jobs: map[string]ferrumnix.JobFunc{
			"refresh": func(ctx context.Context) (string, error) { return mon.refreshAll(ctx) },
		},
		API: lazyHandler(func() http.Handler { return a.Handler() }),
	})
	if err != nil {
		return err
	}
	mon = newMonitor(dir, hosts, p.Core, log)
	a = &api{hosts: hosts, mon: mon, core: p.Core}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return p.ListenAndServe(ctx, env("FERRUMTIX_LISTEN", ":8080"))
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
