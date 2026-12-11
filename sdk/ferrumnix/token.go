// Package ferrumnix ist das SDK für Plugins von FerrumNix (Vertrag: docs/plugin-schnittstelle.md).
// Es übernimmt Kopplung, Prüfung der Tokens des Kerns, Manifest, Auslieferung der Oberfläche,
// Jobs und den Rückkanal zum Kern; das Plugin bringt nur seine API, seine Jobs und seine
// Oberfläche mit.
package ferrumnix

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

// Claims sind die Angaben eines Tokens; gleiches Format wie im Kern (internal/plugins/token.go).
type Claims struct {
	Iss     string `json:"iss"`
	Aud     string `json:"aud"`
	Exp     int64  `json:"exp"`
	Nonce   string `json:"nonce"`
	UserID  int64  `json:"uid,omitempty"`
	User    string `json:"user,omitempty"`
	Admin   bool   `json:"admin,omitempty"`
	Lang    string `json:"lang,omitempty"`
	Request string `json:"rid,omitempty"`
}

// CoreIssuer ist der Aussteller der Tokens des Kerns.
const CoreIssuer = "ferrumnix"

const tokenTTL = 60 * time.Second

var (
	errBadToken = errors.New("invalid token")
	errExpired  = errors.New("token expired")
	errReplay   = errors.New("token replayed")
)

func sign(key []byte, c Claims, now time.Time) (string, error) {
	if c.Exp == 0 {
		c.Exp = now.Add(tokenTTL).Unix()
	}
	if c.Nonce == "" {
		n := make([]byte, 12)
		if _, err := rand.Read(n); err != nil {
			return "", err
		}
		c.Nonce = base64.RawURLEncoding.EncodeToString(n)
	}
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(b)
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac(key, payload)), nil
}

func verify(key []byte, token, iss, aud string, now time.Time, seen *nonceCache) (Claims, error) {
	var c Claims
	if len(key) == 0 {
		return c, errBadToken
	}
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || payload == "" || sig == "" {
		return c, errBadToken
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, mac(key, payload)) {
		return c, errBadToken
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(b, &c) != nil {
		return c, errBadToken
	}
	if c.Iss != iss || c.Aud != aud || c.Nonce == "" {
		return c, errBadToken
	}
	if now.Unix() > c.Exp || c.Exp > now.Add(2*tokenTTL).Unix() {
		return c, errExpired
	}
	if seen != nil && !seen.use(c.Nonce, time.Unix(c.Exp, 0), now) {
		return c, errReplay
	}
	return c, nil
}

func mac(key []byte, payload string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(payload))
	return h.Sum(nil)
}

type nonceCache struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (c *nonceCache) use(n string, exp, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil {
		c.seen = map[string]time.Time{}
	}
	if len(c.seen) > 1000 {
		for k, e := range c.seen {
			if now.After(e) {
				delete(c.seen, k)
			}
		}
	}
	if _, ok := c.seen[n]; ok {
		return false
	}
	c.seen[n] = exp
	return true
}
