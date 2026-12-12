package ferrumnix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Core ist der Rückkanal zum Kern (/plugin-api/, docs/plugin-api.md).
type Core struct {
	p *Plugin
}

// ErrNotPaired: das Plugin ist noch nicht gekoppelt.
var ErrNotPaired = errors.New("not paired")

// ErrNotFound: der Kern kennt den Eintrag nicht (etwa ein Geheimnis, das nicht gesetzt ist).
var ErrNotFound = errors.New("not found")

// CoreError ist eine Fehlerantwort des Kerns.
type CoreError struct {
	Status int
	Code   string
}

func (e *CoreError) Error() string { return fmt.Sprintf("ferrumnix: HTTP %d %s", e.Status, e.Code) }

func (c *Core) do(ctx context.Context, method, path string, body any, out any) error {
	p := c.p
	p.mu.Lock()
	key := p.key
	p.mu.Unlock()
	if len(key) == 0 {
		return ErrNotPaired
	}
	tok, err := sign(key, Claims{Iss: p.o.Manifest.ID, Aud: CoreIssuer}, p.o.Now())
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(p.o.CoreURL, "/")+"/plugin-api"+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "FerrumNix "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := p.o.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(b, &e)
		return &CoreError{Status: res.StatusCode, Code: e.Error}
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// Secret liest einen Zugang ("<name>" oder "<name>:<gerät>").
func (c *Core) Secret(ctx context.Context, name string) (string, error) {
	var out struct {
		Value string `json:"value"`
	}
	err := c.do(ctx, http.MethodGet, "/secrets/"+url.PathEscape(name), nil, &out)
	return out.Value, err
}

// SetSecret speichert einen Zugang verschlüsselt im Kern.
func (c *Core) SetSecret(ctx context.Context, name, value string) error {
	return c.do(ctx, http.MethodPut, "/secrets/"+url.PathEscape(name), map[string]string{"value": value}, nil)
}

// DeleteSecret löscht einen Zugang.
func (c *Core) DeleteSecret(ctx context.Context, name string) error {
	err := c.do(ctx, http.MethodDelete, "/secrets/"+url.PathEscape(name), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// Note ist ein Hinweis an Konten.
type Note struct {
	Kind   string            `json:"kind"`
	Vars   map[string]string `json:"vars,omitempty"`
	Link   string            `json:"link,omitempty"`
	Users  []int64           `json:"users,omitempty"`
	Admins bool              `json:"admins,omitempty"`
}

// Notify legt einen Hinweis an (Art und Texte aus dem Manifest).
func (c *Core) Notify(ctx context.Context, n Note) error {
	return c.do(ctx, http.MethodPost, "/notify", n, nil)
}

// DeleteTile entfernt die Kachel eines Geräts ("<kachel>:<gerät>").
func (c *Core) DeleteTile(ctx context.Context, tile string) error {
	err := c.do(ctx, http.MethodDelete, "/tiles/"+url.PathEscape(tile), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// SetTile meldet die Werte einer Kachel, je Gerät als "<kachel>:<gerät>".
func (c *Core) SetTile(ctx context.Context, tile string, data any) error {
	return c.do(ctx, http.MethodPut, "/tiles/"+url.PathEscape(tile), data, nil)
}

// Audit ergänzt das Protokoll des Kerns.
func (c *Core) Audit(ctx context.Context, user Claims, detail string) error {
	return c.do(ctx, http.MethodPost, "/audit", map[string]any{"requestId": user.Request, "userId": user.UserID, "username": user.User, "detail": detail}, nil)
}

// ActionDone meldet das Ende einer Aktion für das Diagnose-Log von FerrumNix: nur ihre Art (etwa
// "container.restart"), Erfolg, Fehlercode und Dauer, nie Namen oder Pfade. Ein Kern, der das noch
// nicht kennt, überliest es.
func (c *Core) ActionDone(ctx context.Context, action string, ok bool, code string, took time.Duration) error {
	err := c.do(ctx, http.MethodPost, "/action", map[string]any{"action": action, "ok": ok, "error": code, "ms": took.Milliseconds()}, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// Busy fragt, ob ein Neustart von FerrumNix gerade stören würde; reason nennt den Grund (etwa
// "backup"). Ein Kern, der das noch nicht kennt, gilt als frei.
func (c *Core) Busy(ctx context.Context) (reason string, err error) {
	var out struct {
		Reason string `json:"reason"`
	}
	err = c.do(ctx, http.MethodGet, "/busy", nil, &out)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return out.Reason, err
}

// JobResult meldet das Ergebnis eines Jobs.
func (c *Core) JobResult(ctx context.Context, job string, ok bool, msg string) error {
	return c.do(ctx, http.MethodPost, "/jobs/"+url.PathEscape(job)+"/result", map[string]any{"ok": ok, "message": msg}, nil)
}
