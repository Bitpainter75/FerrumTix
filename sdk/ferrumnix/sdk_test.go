package ferrumnix

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ein Token, das der Kern von FerrumNix (internal/plugins.Sign) erzeugt hat: das SDK muss es
// annehmen, sonst passen Kern und Plugins nicht zusammen.
const coreVector = "eyJpc3MiOiJmZXJydW1uaXgiLCJhdWQiOiJsaW51eCIsImV4cCI6MTkwMDAwMDA2MCwibm9uY2UiOiJuMSIsInVpZCI6NywidXNlciI6ImFubmEiLCJhZG1pbiI6dHJ1ZSwibGFuZyI6ImRlIiwicmlkIjoicjEifQ.RaebIVWarlufNz5-m7CXg5uMnCdKM6uN_Vl4E0z-FWQ"

var testKey = []byte("0123456789abcdef0123456789abcdef")

func TestCoreTokenVector(t *testing.T) {
	now := time.Unix(1_900_000_000, 0)
	c, err := verify(testKey, coreVector, CoreIssuer, "linux", now, nil)
	if err != nil || c.UserID != 7 || c.User != "anna" || !c.Admin || c.Lang != "de" || c.Request != "r1" {
		t.Fatalf("core token rejected: %v %+v", err, c)
	}
	// Und umgekehrt: dasselbe Format, das der Kern prüft.
	tok, _ := sign(testKey, Claims{Iss: CoreIssuer, Aud: "linux", Exp: now.Add(time.Minute).Unix(), Nonce: "n1", UserID: 7, User: "anna", Admin: true, Lang: "de", Request: "r1"}, now)
	if tok != coreVector {
		t.Fatalf("sdk signs differently:\n%s\n%s", tok, coreVector)
	}
	if _, err := verify(testKey, coreVector, CoreIssuer, "docker", now, nil); err == nil {
		t.Fatal("wrong audience accepted")
	}
}

// fakeCore prüft die Tokens des Plugins wie der Kern und merkt sich die Aufrufe.
type fakeCore struct {
	mu    sync.Mutex
	key   []byte
	calls []string
	jobs  map[string]string
}

func (f *fakeCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "FerrumNix ")
	if _, err := verify(f.key, tok, "linux", CoreIssuer, time.Now(), nil); err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if strings.HasSuffix(r.URL.Path, "/result") {
		f.jobs[r.URL.Path] = string(b)
	}
	f.mu.Unlock()
	switch {
	case r.URL.Path == "/plugin-api/secrets/ssh:nas":
		writeJSON(w, http.StatusOK, map[string]string{"value": "PRIVATE"})
	case strings.HasPrefix(r.URL.Path, "/plugin-api/secrets/"):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "plugin_not_found"})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestPairingAndBackChannel(t *testing.T) {
	core := &fakeCore{jobs: map[string]string{}}
	coreSrv := httptest.NewServer(core)
	defer coreSrv.Close()
	var logBuf bytes.Buffer
	ran := make(chan struct{}, 1)
	p, err := New(Options{
		Manifest: Manifest{ID: "linux", Version: "0.1.0", Name: Text{"en": "Linux"}, UI: &UI{Element: "ferrumtix-linux"}},
		DataDir:  t.TempDir(),
		CoreURL:  coreSrv.URL,
		UI:       []byte("customElements.define('ferrumtix-linux', class extends HTMLElement {})"),
		Log:      slog.New(slog.NewTextHandler(&logBuf, nil)),
		Jobs: map[string]JobFunc{"refresh": func(ctx context.Context) (string, error) {
			ran <- struct{}{}
			return "3/3 online", nil
		}},
		API: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, _ := UserFrom(r.Context())
			writeJSON(w, http.StatusOK, map[string]any{"path": r.URL.Path, "user": c.User})
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(p.Handler())
	defer srv.Close()

	// Manifest mit Hash der Oberfläche.
	var man Manifest
	res, _ := http.Get(srv.URL + "/ferrumnix/manifest")
	json.NewDecoder(res.Body).Decode(&man)
	if man.UI == nil || len(man.UI.SHA256) != 64 || man.UI.Module != "ui/plugin.js" {
		t.Fatalf("manifest ui %+v", man.UI)
	}

	// Code aus dem Log.
	i := strings.Index(logBuf.String(), "code=")
	if i < 0 {
		t.Fatalf("no pairing code in log: %s", logBuf.String())
	}
	code := logBuf.String()[i+5 : i+11]
	pair := func(code string) int {
		body, _ := json.Marshal(pairRequest{Code: code, Key: base64.StdEncoding.EncodeToString(testKey), Plugin: "linux", API: 1})
		res, err := http.Post(srv.URL+"/ferrumnix/pair", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	if s := pair("000000"); s != http.StatusForbidden && code != "000000" {
		t.Fatalf("wrong code: %d", s)
	}
	if s := pair(code); s != http.StatusOK {
		t.Fatalf("pair: %d", s)
	}
	if s := pair(code); s != http.StatusConflict {
		t.Fatalf("second pair: %d", s)
	}
	core.key = testKey

	// Anfragen des Kerns: ohne Token abgelehnt, mit Token durchgereicht.
	call := func(method, path string, c Claims) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		if c.Aud != "" {
			tok, _ := sign(testKey, c, time.Now())
			req.Header.Set("X-FerrumNix-Token", tok)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := call("GET", "/api/hosts", Claims{}); res.StatusCode != 401 {
		t.Fatalf("api without token: %d", res.StatusCode)
	}
	res = call("GET", "/api/hosts", Claims{Iss: CoreIssuer, Aud: "linux", User: "anna"})
	var got map[string]any
	json.NewDecoder(res.Body).Decode(&got)
	if got["user"] != "anna" || got["path"] != "/api/hosts" {
		t.Fatalf("api: %v", got)
	}
	if res := call("GET", "/ui/plugin.js", Claims{Iss: CoreIssuer, Aud: "linux"}); res.StatusCode != 200 {
		t.Fatalf("ui: %d", res.StatusCode)
	}
	if res := call("GET", "/ferrumnix/health", Claims{Iss: CoreIssuer, Aud: "docker"}); res.StatusCode != 401 {
		t.Fatalf("health with foreign audience: %d", res.StatusCode)
	}

	// Rückkanal.
	ctx := context.Background()
	if v, err := p.Core.Secret(ctx, "ssh:nas"); err != nil || v != "PRIVATE" {
		t.Fatalf("secret: %v %q", err, v)
	}
	if _, err := p.Core.Secret(ctx, "ssh"); err != ErrNotFound {
		t.Fatalf("missing secret: %v", err)
	}
	if err := p.Core.Notify(ctx, Note{Kind: "host_down", Vars: map[string]string{"host": "nas"}, Admins: true}); err != nil {
		t.Fatal(err)
	}

	// Der Pfad zählt: ein falscher gälte als "kennt der Kern nicht" und damit als frei.
	p.Core.Busy(ctx)
	p.Core.ActionDone(ctx, "container.restart", true, "", time.Second)
	core.mu.Lock()
	calls := strings.Join(core.calls, "\n")
	core.mu.Unlock()
	if !strings.Contains(calls, "GET /plugin-api/busy") || !strings.Contains(calls, "POST /plugin-api/action") {
		t.Fatalf("calls: %s", calls)
	}

	// Job: der Kern löst aus, das Ergebnis kommt über den Rückkanal.
	if res := call("POST", "/ferrumnix/jobs/refresh", Claims{Iss: CoreIssuer, Aud: "linux"}); res.StatusCode != http.StatusAccepted {
		t.Fatalf("job: %d", res.StatusCode)
	}
	<-ran
	deadline := time.Now().Add(3 * time.Second)
	for {
		core.mu.Lock()
		r := core.jobs["/plugin-api/jobs/refresh/result"]
		core.mu.Unlock()
		if strings.Contains(r, "3/3 online") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job result missing: %v", core.calls)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Entkoppeln: neuer Code, Anfragen werden abgelehnt.
	if res := call("POST", "/ferrumnix/unpair", Claims{Iss: CoreIssuer, Aud: "linux"}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("unpair: %d", res.StatusCode)
	}
	if p.Paired() {
		t.Fatal("still paired")
	}
	if res := call("GET", "/ferrumnix/health", Claims{Iss: CoreIssuer, Aud: "linux"}); res.StatusCode != 401 {
		t.Fatalf("health after unpair: %d", res.StatusCode)
	}
}

// Nach zehn falschen Codes ist eine Minute Pause, auch für den richtigen; danach geht er wieder.
func TestPairingPause(t *testing.T) {
	now := time.Now()
	var logBuf bytes.Buffer
	p, err := New(Options{Manifest: Manifest{ID: "linux"}, DataDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(&logBuf, nil)), Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	pair := func(code string) int {
		body, _ := json.Marshal(pairRequest{Code: code, Key: base64.StdEncoding.EncodeToString(testKey), Plugin: "linux", API: 1})
		rec := httptest.NewRecorder()
		p.handlePair(rec, httptest.NewRequest("POST", "/ferrumnix/pair", bytes.NewReader(body)))
		return rec.Code
	}
	for i := range maxPairFails {
		if st := pair("falsch"); st != http.StatusForbidden {
			t.Fatalf("attempt %d: %d", i, st)
		}
	}
	if st := pair(p.code); st != http.StatusTooManyRequests {
		t.Fatalf("during the pause: %d", st)
	}
	now = now.Add(pairPause)
	if st := pair(p.code); st != http.StatusOK {
		t.Fatalf("after the pause: %d", st)
	}
}
