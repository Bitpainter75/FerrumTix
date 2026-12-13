package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"golang.org/x/crypto/ssh"
)

// backend sind die Teile des Kerns, die die API braucht (im Test ersetzt).
type backend interface {
	coreAPI
	SetSecret(ctx context.Context, name, value string) error
	DeleteSecret(ctx context.Context, name string) error
	Audit(ctx context.Context, user ferrumnix.Claims, detail string) error
}

type api struct {
	hosts *hostStore
	mon   *monitor
	core  backend
}

// hostView ist ein Gerät mit Zustand für die Oberfläche.
type hostView struct {
	Host
	Status Status `json:"status"`
	// Trouble sind die Container mit einem Befund.
	Trouble []Trouble `json:"trouble,omitempty"`
	Level   string    `json:"level"`
	// TileFields ist die gültige Auswahl der Kachel (auch ohne eigene).
	TileFields []string `json:"tileFields"`
	// AlertsNow sind die gültigen Hinweise (auch ohne eigene Einstellung).
	AlertsNow Alerts `json:"alertsNow"`
}

func (a *api) view(h Host) hostView {
	st := a.mon.get(h.ID)
	st.NotifiedFull, st.NotifiedRaid, st.NotifiedFailed, st.NotifiedHigh, st.HighSince = nil, nil, nil, nil, nil
	bad := st.trouble()
	level := st.level(h.alerts())
	st.Containers = nil
	return hostView{Trouble: bad, Host: h, Status: st, Level: level, TileFields: h.Tile.fields(), AlertsNow: h.alerts()}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeMax(w, r, v, 64<<10)
}

func decodeMax(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	if json.NewDecoder(io.LimitReader(r.Body, max)).Decode(v) != nil {
		ferrumnix.WriteError(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errHostMissing):
		ferrumnix.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errHostExists), errors.Is(err, errBusy), errors.Is(err, errConflict):
		ferrumnix.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errHostInvalid), errors.Is(err, errBadAction), errors.Is(err, errTooLarge), errors.Is(err, errNotText), errors.Is(err, errOwnProject):
		ferrumnix.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errFileAccess):
		ferrumnix.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errConnect), errors.Is(err, errAuthFailed), errors.Is(err, errHostKeyChanged),
		errors.Is(err, errHostKeyMissing), errors.Is(err, errNoCredential), errors.Is(err, errNoSudo), errors.Is(err, errDSM), errors.Is(err, errSnapGone), errors.Is(err, errOnlyLinks), errors.Is(err, context.DeadlineExceeded):
		ferrumnix.WriteError(w, http.StatusUnprocessableEntity, errCode(err))
	default:
		ferrumnix.WriteError(w, http.StatusInternalServerError, "internal")
	}
}

// hostInput sind die Angaben beim Anlegen und Ändern. Das Kennwort geht nur in den Kern.
type hostInput struct {
	Host
	Password string `json:"password"`
}

// refresh fragt ein Gerät ab, meldet seine Kachel und stößt die Zählung der Updates an, wenn sie
// fällig ist.
func (a *api) refresh(ctx context.Context, h Host) {
	a.mon.check(ctx, h, true)
	a.mon.publishTile(context.WithoutCancel(ctx), h)
	a.mon.maybeCountUpdates(h)
}

// Handler beantwortet /api/... (vom Kern durchgereicht; der Kern hat Konto, Rechte und Netz
// schon geprüft).
func (a *api) Handler() http.Handler {
	mux := http.NewServeMux()
	a.downloadRoutes(mux)
	mux.HandleFunc("GET /api/hosts", func(w http.ResponseWriter, r *http.Request) {
		// live: eine offene Seite sieht zu, alle Geräte oder eines. Geantwortet wird sofort mit dem
		// bekannten Stand, der neue kommt mit der nächsten Anfrage.
		if v := r.URL.Query().Get("live"); v == "all" {
			a.mon.watch(a.hosts.list())
		} else if h, ok := a.hosts.get(v); ok {
			a.mon.watch([]Host{h})
		}
		out := []hostView{}
		for _, h := range a.hosts.list() {
			out = append(out, a.view(h))
		}
		ferrumnix.WriteJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Address string `json:"address"`
			Port    int    `json:"port"`
		}
		if !decode(w, r, &in) {
			return
		}
		h := Host{Name: "scan", Address: in.Address, Port: in.Port, User: "scan"}
		if err := h.normalize(); err != nil {
			fail(w, err)
			return
		}
		key, fp, err := scanHostKey(r.Context(), h.Address, h.Port)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, map[string]string{"hostKey": key, "fingerprint": fp})
	})
	mux.HandleFunc("POST /api/hosts", func(w http.ResponseWriter, r *http.Request) {
		var in hostInput
		if !decode(w, r, &in) {
			return
		}
		h := in.Host
		h.ID, h.Tile, h.Alerts, h.Updates, h.Projects, h.Docker = "", TileConfig{}, nil, UpdatePlan{}, nil, DockerPlan{}
		if err := h.normalize(); err != nil {
			fail(w, err)
			return
		}
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(h.HostKey)); err != nil {
			fail(w, errHostKeyMissing)
			return
		}
		h.Created = a.mon.now()
		if err := a.hosts.add(h); err != nil {
			fail(w, err)
			return
		}
		if h.Auth == "password" && in.Password != "" {
			if err := a.core.SetSecret(r.Context(), "password:"+h.ID, in.Password); err != nil {
				a.hosts.remove(h.ID)
				fail(w, err)
				return
			}
		}
		go a.refresh(context.Background(), h)
		ferrumnix.WriteJSON(w, http.StatusCreated, a.view(h))
	})
	mux.HandleFunc("PUT /api/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		old, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		var in hostInput
		if !decode(w, r, &in) {
			return
		}
		h := in.Host
		h.ID, h.Tile, h.Alerts, h.Updates, h.Disabled, h.Projects, h.Docker = old.ID, old.Tile, old.Alerts, old.Updates, old.Disabled, old.Projects, old.Docker
		if h.HostKey == "" || (h.Address == old.Address && h.Port == old.Port && strings.TrimSpace(in.HostKey) == "") {
			h.HostKey = old.HostKey
		}
		if err := h.normalize(); err != nil {
			fail(w, err)
			return
		}
		if (h.Address != old.Address || h.Port != old.Port) && h.HostKey == old.HostKey {
			// Andere Adresse: der Host-Schlüssel muss neu bestätigt werden.
			fail(w, errHostKeyMissing)
			return
		}
		if err := a.hosts.update(h); err != nil {
			fail(w, err)
			return
		}
		if h.Auth == "password" && in.Password != "" {
			if err := a.core.SetSecret(r.Context(), "password:"+h.ID, in.Password); err != nil {
				fail(w, err)
				return
			}
		}
		if h.Auth == "key" {
			a.core.DeleteSecret(r.Context(), "password:"+h.ID)
		}
		a.mon.resetSlow(h.ID)
		if h.Address != old.Address || h.Port != old.Port || h.User != old.User {
			a.mon.terms.closeHost(h.ID)
		}
		go a.refresh(context.Background(), h)
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("DELETE /api/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := a.hosts.remove(id); err != nil {
			fail(w, err)
			return
		}
		a.mon.forget(id)
		a.mon.terms.closeHost(id)
		a.core.DeleteSecret(r.Context(), "password:"+id)
		a.core.DeleteSecret(r.Context(), "ssh:"+id)
		a.core.DeleteTile(context.WithoutCancel(r.Context()), tileName(id))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/hosts/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		a.refresh(r.Context(), h)
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("POST /api/check", func(w http.ResponseWriter, r *http.Request) {
		a.mon.refresh(r.Context(), true)
		w.WriteHeader(http.StatusNoContent)
	})
	// Neue Images suchen; Dateien eines Projekts lesen und ändern.
	mux.HandleFunc("POST /api/hosts/{id}/images", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), detailTimeout)
		defer cancel()
		if err := a.mon.checkImages(ctx, h); err != nil {
			fail(w, err)
			return
		}
		a.mon.publishTile(context.WithoutCancel(ctx), h)
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("GET /api/hosts/{id}/projects/{name}/files", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.projectFiles(r.Context(), h, r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("PUT /api/hosts/{id}/projects/{name}/files", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		var in struct{ Path, Content, Etag string }
		if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in) != nil {
			ferrumnix.WriteError(w, http.StatusBadRequest, "bad_request")
			return
		}
		res, err := a.mon.saveProjectFile(r.Context(), h, r.PathValue("name"), in.Path, in.Content, in.Etag)
		if err != nil {
			fail(w, err)
			return
		}
		if res.Error == "" {
			user, _ := ferrumnix.UserFrom(r.Context())
			a.core.Audit(context.WithoutCancel(r.Context()), user, "project.edit "+r.PathValue("name")+" on "+h.Name+": ok")
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	// Projekte, die sich im Zeitfenster von selbst aktualisieren.
	mux.HandleFunc("PUT /api/hosts/{id}/docker", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			DockerPlan
			Auto []string `json:"auto"`
		}
		if !decode(w, r, &in) {
			return
		}
		check := UpdatePlan{Auto: len(in.Auto) > 0, Days: in.Days, From: in.From, To: in.To}
		if !check.normalize() || len(in.Auto) > 200 || slices.ContainsFunc(in.Auto, func(s string) bool { return !validProject.MatchString(s) }) {
			ferrumnix.WriteError(w, http.StatusBadRequest, "updates_invalid")
			return
		}
		in.Days = check.Days
		if err := a.hosts.setDocker(r.PathValue("id"), in.DockerPlan, in.Auto); err != nil {
			fail(w, err)
			return
		}
		h, _ := a.hosts.get(r.PathValue("id"))
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	// Status und Protokoll eines Dienstes; der Name steht in der Abfrage, weil er Zeichen wie "\\" tragen kann.
	mux.HandleFunc("GET /api/hosts/{id}/unit", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.unitInfo(r.Context(), h, r.URL.Query().Get("name"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/containers/{name}/info", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.containerInfo(r.Context(), h, r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/shares/{name}/files", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.snapFiles(r.Context(), h, r.PathValue("name"), r.URL.Query().Get("snapshot"), r.URL.Query().Get("path"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/replicas", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.replicas(r.Context(), h)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/shares/{name}/snapshots", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.shareSnapshots(r.Context(), h, r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	// Updates je Gerät (Zeitfenster, Snapshot davor), Gäste zur Auswahl und Reihen über mehrere.
	mux.HandleFunc("PUT /api/hosts/{id}/updates", func(w http.ResponseWriter, r *http.Request) {
		var in UpdatePlan
		if !decode(w, r, &in) {
			return
		}
		if !in.normalize() {
			ferrumnix.WriteError(w, http.StatusBadRequest, "updates_invalid")
			return
		}
		if in.Snapshot {
			if _, ok := a.hosts.get(in.Node); !ok || in.Node == r.PathValue("id") {
				ferrumnix.WriteError(w, http.StatusBadRequest, "updates_invalid")
				return
			}
		}
		if err := a.hosts.setUpdates(r.PathValue("id"), in); err != nil {
			fail(w, err)
			return
		}
		h, _ := a.hosts.get(r.PathValue("id"))
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("GET /api/guests", func(w http.ResponseWriter, r *http.Request) {
		ferrumnix.WriteJSON(w, http.StatusOK, a.mon.allGuests(r.Context()))
	})
	mux.HandleFunc("GET /api/batch", func(w http.ResponseWriter, r *http.Request) {
		ferrumnix.WriteJSON(w, http.StatusOK, a.mon.batchOf())
	})
	mux.HandleFunc("POST /api/batch", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Hosts  []string `json:"hosts"`
			Action string   `json:"action"`
		}
		if !decode(w, r, &in) {
			return
		}
		user, _ := ferrumnix.UserFrom(r.Context())
		b, err := a.mon.startBatch(in.Hosts, in.Action, false, user, a.core.Audit)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusAccepted, b)
	})
	mux.HandleFunc("DELETE /api/batch", func(w http.ResponseWriter, r *http.Request) {
		a.mon.stopBatch()
		w.WriteHeader(http.StatusNoContent)
	})
	// Verlauf der Messwerte: range day, week, month oder year.
	mux.HandleFunc("GET /api/hosts/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		v, ok := a.mon.history.view(h.ID, a.mon.now(), r.URL.Query().Get("range"))
		if !ok {
			ferrumnix.WriteError(w, http.StatusBadRequest, "bad_request")
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, v)
	})
	// Datenträger jetzt prüfen (sonst zusammen mit dem Zählen der Updates).
	mux.HandleFunc("POST /api/hosts/{id}/health", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), detailTimeout)
		defer cancel()
		if err := a.mon.checkHealth(ctx, h); err != nil {
			fail(w, err)
			return
		}
		a.mon.publishTile(context.WithoutCancel(ctx), h)
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	// Hinweise: was das Gerät meldet und ab welcher Schwelle; all übernimmt es für alle Geräte.
	mux.HandleFunc("PUT /api/hosts/{id}/alerts", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Alerts
			All bool `json:"all"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !in.Alerts.valid() {
			ferrumnix.WriteError(w, http.StatusBadRequest, "alerts_invalid")
			return
		}
		if err := a.hosts.setAlerts(r.PathValue("id"), in.Alerts, in.All); err != nil {
			fail(w, err)
			return
		}
		h, _ := a.hosts.get(r.PathValue("id"))
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	// Einzelheiten, jedes Mal frisch vom Gerät.
	mux.HandleFunc("GET /api/hosts/{id}/{part}", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.details(r.Context(), h, r.PathValue("part"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/guests/{type}/{vmid}/snapshots", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		vmid, _ := strconv.Atoi(r.PathValue("vmid"))
		res, err := a.mon.snapshots(r.Context(), h, r.PathValue("type"), vmid)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/terminal", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		a.serveTerminal(w, r, h)
	})
	mux.HandleFunc("GET /api/hosts/{id}/guests/{type}/{vmid}/config", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		vmid, _ := strconv.Atoi(r.PathValue("vmid"))
		res, err := a.mon.guestConfig(r.Context(), h, r.PathValue("type"), vmid)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/hosts/{id}/containers/{name}/logs", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		res, err := a.mon.containerLogs(r.Context(), h, r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, map[string]string{"log": res})
	})
	// Kachel in der Übersicht: was sie zeigt; all übernimmt die Auswahl für alle Geräte.
	mux.HandleFunc("PUT /api/hosts/{id}/tile", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			TileConfig
			All bool `json:"all"`
		}
		if !decode(w, r, &in) {
			return
		}
		if err := a.hosts.setTile(r.PathValue("id"), in.TileConfig.normalize(), in.All); err != nil {
			fail(w, err)
			return
		}
		ctx := context.WithoutCancel(r.Context())
		for _, h := range a.hosts.list() {
			if in.All || h.ID == r.PathValue("id") {
				a.mon.publishTile(ctx, h)
			}
		}
		h, _ := a.hosts.get(r.PathValue("id"))
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("POST /api/hosts/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		var in actionRequest
		if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&in) != nil {
			ferrumnix.WriteError(w, http.StatusBadRequest, "bad_request")
			return
		}
		user, _ := ferrumnix.UserFrom(r.Context())
		run, err := a.mon.startAction(h, in, user, a.core.Audit)
		if err != nil {
			fail(w, err)
			return
		}
		ferrumnix.WriteJSON(w, http.StatusAccepted, run.snapshot())
	})
	mux.HandleFunc("GET /api/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		run, ok := a.mon.runOf(r.PathValue("id"))
		if !ok {
			ferrumnix.WriteError(w, http.StatusNotFound, "run_not_found")
			return
		}
		ferrumnix.WriteJSON(w, http.StatusOK, run.snapshot())
	})
	// Öffentlicher Teil des gemeinsamen Schlüssels "ssh" zum Eintragen auf den Geräten.
	mux.HandleFunc("GET /api/key", func(w http.ResponseWriter, r *http.Request) {
		pem, err := a.core.Secret(r.Context(), "ssh")
		if errors.Is(err, ferrumnix.ErrNotFound) {
			ferrumnix.WriteJSON(w, http.StatusOK, map[string]any{"set": false})
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		signer, err := ssh.ParsePrivateKey([]byte(pem))
		if err != nil {
			ferrumnix.WriteError(w, http.StatusUnprocessableEntity, "bad_key")
			return
		}
		pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
		ferrumnix.WriteJSON(w, http.StatusOK, map[string]any{"set": true, "publicKey": pub + " ferrumtix", "fingerprint": ssh.FingerprintSHA256(signer.PublicKey())})
	})
	return mux
}
