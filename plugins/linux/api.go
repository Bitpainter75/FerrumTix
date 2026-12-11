package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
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
	Level  string `json:"level"`
}

func (a *api) view(h Host) hostView {
	st := a.mon.get(h.ID)
	st.NotifiedFull = nil
	return hostView{Host: h, Status: st, Level: st.level()}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v) != nil {
		ferrumnix.WriteError(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errHostMissing):
		ferrumnix.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errHostExists), errors.Is(err, errBusy):
		ferrumnix.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, errHostInvalid), errors.Is(err, errBadAction):
		ferrumnix.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errConnect), errors.Is(err, errAuthFailed), errors.Is(err, errHostKeyChanged),
		errors.Is(err, errHostKeyMissing), errors.Is(err, errNoCredential):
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

// Handler beantwortet /api/... (vom Kern durchgereicht; der Kern hat Konto, Rechte und Netz
// schon geprüft).
func (a *api) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/hosts", func(w http.ResponseWriter, r *http.Request) {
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
		h.ID = ""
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
		go a.mon.check(context.Background(), h)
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
		h.ID = old.ID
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
		go a.mon.check(context.Background(), h)
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("DELETE /api/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := a.hosts.remove(id); err != nil {
			fail(w, err)
			return
		}
		a.mon.forget(id)
		a.core.DeleteSecret(r.Context(), "password:"+id)
		a.core.DeleteSecret(r.Context(), "ssh:"+id)
		a.mon.publishTile(context.WithoutCancel(r.Context()))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/hosts/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		a.mon.check(r.Context(), h)
		a.mon.publishTile(context.WithoutCancel(r.Context()))
		ferrumnix.WriteJSON(w, http.StatusOK, a.view(h))
	})
	mux.HandleFunc("POST /api/hosts/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		var in struct {
			Action string `json:"action"`
		}
		if !decode(w, r, &in) {
			return
		}
		user, _ := ferrumnix.UserFrom(r.Context())
		run, err := a.mon.startAction(h, in.Action, user, a.core.Audit)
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
		ferrumnix.WriteJSON(w, http.StatusOK, map[string]any{"set": true, "publicKey": pub + " ferrumtix-linux", "fingerprint": ssh.FingerprintSHA256(signer.PublicKey())})
	})
	return mux
}
