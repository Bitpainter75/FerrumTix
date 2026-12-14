package ferrumnix

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// JobFunc ist ein Job des Plugins. Die Meldung erscheint im Kern beim letzten Lauf.
type JobFunc func(ctx context.Context) (string, error)

// Options beschreiben ein Plugin.
type Options struct {
	Manifest Manifest
	// DataDir ist der Datenordner des Plugins (Kopplung, eigene Daten).
	DataDir string
	// CoreURL ist die Adresse des Kerns im internen Netz für den Rückkanal, etwa
	// http://ferrumnix:8080.
	CoreURL string
	// API beantwortet die Anfragen unter /api/... (vom Kern durchgereicht, Konto im Kontext, siehe
	// UserFrom).
	API http.Handler
	// Jobs je ID aus dem Manifest.
	Jobs map[string]JobFunc
	// UI ist das ES-Modul der Oberfläche (Web Component, Name in Manifest.UI.Element).
	UI  []byte
	Log *slog.Logger
	// Now und Client für Tests.
	Now    func() time.Time
	Client *http.Client
}

// pairCodeTTL: so lange gilt ein Kopplungscode.
const pairCodeTTL = 15 * time.Minute

// Nach maxPairFails falschen Codes nimmt das Plugin pairPause lang keinen mehr an. Sonst ließen sich
// die sechs Stellen aus dem internen Netz durchprobieren.
const (
	maxPairFails = 10
	pairPause    = time.Minute
)

// Plugin ist ein laufendes Plugin.
type Plugin struct {
	o      Options
	mu     sync.Mutex
	key    []byte
	code   string
	codeAt time.Time
	fails  int       // falsche Codes seit der letzten Pause
	pause  time.Time // bis dahin keine Versuche
	nonces nonceCache
	jobsMu sync.Mutex
	active map[string]bool
	// Core spricht mit dem Kern (Rückkanal).
	Core *Core
}

type pairingState struct {
	Key string `json:"key"`
}

// New legt das Plugin an und liest eine bestehende Kopplung aus dem Datenordner.
func New(o Options) (*Plugin, error) {
	if o.Log == nil {
		o.Log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 30 * time.Second}
	}
	if o.Manifest.API == 0 {
		o.Manifest.API = 1
	}
	if o.UI != nil {
		sum := sha256.Sum256(o.UI)
		if o.Manifest.UI == nil {
			o.Manifest.UI = &UI{}
		}
		o.Manifest.UI.Module = "ui/plugin.js"
		o.Manifest.UI.SHA256 = hex.EncodeToString(sum[:])
	}
	if err := os.MkdirAll(o.DataDir, 0o700); err != nil {
		return nil, err
	}
	p := &Plugin{o: o, active: map[string]bool{}}
	p.Core = &Core{p: p}
	b, err := os.ReadFile(p.statePath())
	switch {
	case err == nil:
		var st pairingState
		if json.Unmarshal(b, &st) == nil {
			p.key, _ = base64.StdEncoding.DecodeString(st.Key)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	if len(p.key) == 0 {
		p.newCode()
	} else {
		o.Log.Info("plugin paired", "plugin", o.Manifest.ID)
	}
	return p, nil
}

// Manifest gibt das Manifest, wie das Plugin es ausliefert.
func (p *Plugin) Manifest() Manifest { return p.o.Manifest }

// Paired sagt, ob das Plugin gekoppelt ist.
func (p *Plugin) Paired() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.key) > 0
}

func (p *Plugin) statePath() string { return filepath.Join(p.o.DataDir, "pairing.json") }

// newCode erzeugt einen sechsstelligen Kopplungscode und schreibt ihn ins Log.
func (p *Plugin) newCode() {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return
	}
	p.code = fmt.Sprintf("%06d", n.Int64())
	p.codeAt = p.o.Now()
	p.o.Log.Info("pairing code for FerrumNix (valid 15 minutes, restart the plugin for a new one)", "plugin", p.o.Manifest.ID, "code", p.code)
}

type pairRequest struct {
	Code   string `json:"code"`
	Key    string `json:"key"`
	Plugin string `json:"plugin"`
	API    int    `json:"api"`
}

func (p *Plugin) handlePair(w http.ResponseWriter, r *http.Request) {
	var req pairRequest
	if json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&req) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.key) > 0 {
		http.Error(w, "already paired", http.StatusConflict)
		return
	}
	if p.o.Now().Before(p.pause) {
		http.Error(w, "too many attempts, wait a minute", http.StatusTooManyRequests)
		return
	}
	if p.code == "" || p.o.Now().Sub(p.codeAt) > pairCodeTTL {
		p.newCode()
		http.Error(w, "code expired", http.StatusForbidden)
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Code)), []byte(p.code)) != 1 || req.Plugin != p.o.Manifest.ID {
		if p.fails++; p.fails >= maxPairFails {
			p.fails, p.pause = 0, p.o.Now().Add(pairPause)
			p.o.Log.Warn("too many wrong pairing codes, pausing for a minute", "plugin", p.o.Manifest.ID)
		}
		http.Error(w, "wrong code", http.StatusForbidden)
		return
	}
	key, err := base64.StdEncoding.DecodeString(req.Key)
	if err != nil || len(key) < 32 {
		http.Error(w, "bad key", http.StatusBadRequest)
		return
	}
	b, _ := json.Marshal(pairingState{Key: req.Key})
	if err := writeFileAtomic(p.statePath(), b); err != nil {
		http.Error(w, "cannot store pairing", http.StatusInternalServerError)
		return
	}
	p.key, p.code, p.fails = key, "", 0
	p.o.Log.Info("paired with FerrumNix", "plugin", p.o.Manifest.ID)
	writeJSON(w, http.StatusOK, map[string]string{"id": p.o.Manifest.ID})
}

func (p *Plugin) unpair() {
	p.mu.Lock()
	defer p.mu.Unlock()
	os.Remove(p.statePath())
	p.key = nil
	p.o.Log.Info("unpaired by FerrumNix", "plugin", p.o.Manifest.ID)
	p.newCode()
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// WriteJSON schreibt eine JSON-Antwort.
func WriteJSON(w http.ResponseWriter, status int, v any) { writeJSON(w, status, v) }

// WriteError schreibt {"error": code}.
func WriteError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

type claimsKey struct{}

// UserFrom gibt die Angaben des Kontos, für das der Kern die Anfrage durchreicht.
func UserFrom(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsKey{}).(Claims)
	return c, ok
}

// WithUser legt Angaben eines Kontos in einen Kontext (für Tests).
func WithUser(ctx context.Context, c Claims) context.Context {
	return context.WithValue(ctx, claimsKey{}, c)
}

// fromCore prüft das Token des Kerns.
func (p *Plugin) fromCore(r *http.Request) (Claims, bool) {
	p.mu.Lock()
	key := p.key
	p.mu.Unlock()
	c, err := verify(key, r.Header.Get("X-FerrumNix-Token"), CoreIssuer, p.o.Manifest.ID, p.o.Now(), &p.nonces)
	return c, err == nil
}

// Handler ist der HTTP-Server des Plugins.
func (p *Plugin) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ferrumnix/manifest", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, p.o.Manifest)
	})
	mux.HandleFunc("POST /ferrumnix/pair", p.handlePair)
	core := func(h http.HandlerFunc) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := p.fromCore(r)
			if !ok {
				WriteError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			h(w, r.WithContext(WithUser(r.Context(), c)))
		})
	}
	mux.Handle("POST /ferrumnix/unpair", core(func(w http.ResponseWriter, r *http.Request) {
		p.unpair()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.Handle("GET /ferrumnix/health", core(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": p.o.Manifest.Version})
	}))
	mux.Handle("POST /ferrumnix/jobs/{job}", core(func(w http.ResponseWriter, r *http.Request) {
		job := r.PathValue("job")
		fn, ok := p.o.Jobs[job]
		if !ok {
			WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		p.startJob(job, fn)
		w.WriteHeader(http.StatusAccepted)
	}))
	if p.o.UI != nil {
		mux.Handle("GET /ui/plugin.js", core(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(p.o.UI)
		}))
	}
	if p.o.API != nil {
		mux.Handle("/api/", core(func(w http.ResponseWriter, r *http.Request) {
			p.o.API.ServeHTTP(w, r)
		}))
	}
	return mux
}

// startJob lässt einen Job im Hintergrund laufen (nie doppelt) und meldet das Ergebnis dem Kern.
func (p *Plugin) startJob(job string, fn JobFunc) {
	p.jobsMu.Lock()
	if p.active[job] {
		p.jobsMu.Unlock()
		return
	}
	p.active[job] = true
	p.jobsMu.Unlock()
	go func() {
		defer func() {
			p.jobsMu.Lock()
			delete(p.active, job)
			p.jobsMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		msg, err := runSafe(ctx, fn)
		ok := err == nil
		if err != nil {
			msg = err.Error()
			p.o.Log.Warn("job failed", "job", job, "error", err)
		}
		if err := p.Core.JobResult(ctx, job, ok, msg); err != nil {
			p.o.Log.Warn("job result not delivered", "job", job, "error", err)
		}
	}()
}

// RunJob lässt einen Job sofort laufen, als hätte der Kern ihn ausgelöst.
func (p *Plugin) RunJob(job string) bool {
	fn, ok := p.o.Jobs[job]
	if ok {
		p.startJob(job, fn)
	}
	return ok
}

func runSafe(ctx context.Context, fn JobFunc) (msg string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn(ctx)
}

// ListenAndServe startet den Server und beendet ihn sauber, wenn ctx endet.
func (p *Plugin) ListenAndServe(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	p.o.Log.Info("plugin listening", "plugin", p.o.Manifest.ID, "version", p.o.Manifest.Version, "addr", addr, "core", p.o.CoreURL)
	err := srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
