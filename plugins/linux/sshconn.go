package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"golang.org/x/crypto/ssh"
)

// Fehler der Verbindung, als Code für die Oberfläche.
var (
	errNoCredential   = errors.New("no_credential")
	errHostKeyChanged = errors.New("host_key_changed")
	errHostKeyMissing = errors.New("host_key_unconfirmed")
	errAuthFailed     = errors.New("auth_failed")
	errConnect        = errors.New("connect_failed")
	errNoSudo         = errors.New("no_sudo")
)

const dialTimeout = 15 * time.Second

// handshakeTimeout begrenzt den Aufbau der SSH-Verbindung samt Anmeldung (im Test kürzer).
// ssh.ClientConfig.Timeout gilt nur für ssh.Dial: ohne eigene Frist wartete ein Gerät, das die
// Verbindung annimmt und dann schweigt, für immer und hielte den Job "refresh" aller Geräte an.
var handshakeTimeout = 30 * time.Second

// secrets liest Zugänge aus dem Kern (im Test ersetzt).
type secretSource interface {
	Secret(ctx context.Context, name string) (string, error)
}

// signerFor liefert den Schlüssel eines Geräts: "ssh:<id>", sonst der gemeinsame "ssh".
func signerFor(ctx context.Context, sec secretSource, h Host) (ssh.Signer, error) {
	for _, name := range []string{"ssh:" + h.ID, "ssh"} {
		pem, err := sec.Secret(ctx, name)
		if errors.Is(err, ferrumnix.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		signer, err := ssh.ParsePrivateKey([]byte(pem))
		if err != nil {
			return nil, fmt.Errorf("ssh key %s: %w", name, err)
		}
		return signer, nil
	}
	return nil, errNoCredential
}

// authFor baut die Anmeldung eines Geräts und gibt bei Kennwort-Anmeldung das Kennwort zurück
// (für sudo -S).
func authFor(ctx context.Context, sec secretSource, h Host) ([]ssh.AuthMethod, string, error) {
	if h.Auth == "password" {
		pw, err := sec.Secret(ctx, "password:"+h.ID)
		if errors.Is(err, ferrumnix.ErrNotFound) {
			return nil, "", errNoCredential
		}
		if err != nil {
			return nil, "", err
		}
		ki := ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			out := make([]string, len(qs))
			for i := range qs {
				out[i] = pw
			}
			return out, nil
		})
		return []ssh.AuthMethod{ssh.Password(pw), ki}, pw, nil
	}
	signer, err := signerFor(ctx, sec, h)
	if err != nil {
		return nil, "", err
	}
	return []ssh.AuthMethod{ssh.PublicKeys(signer)}, "", nil
}

// scanHostKey verbindet sich ohne Anmeldung und liefert den Host-Schlüssel des Geräts (für die
// Bestätigung des Fingerabdrucks beim Anlegen).
func scanHostKey(ctx context.Context, addr string, port int) (string, string, error) {
	var got ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User: "ferrumtix-scan",
		Auth: []ssh.AuthMethod{ssh.Password("")},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			got = key
			return errors.New("scan only")
		},
		Timeout: dialTimeout,
	}
	conn, err := dialContext(ctx, addr, port)
	if err != nil {
		return "", "", errConnect
	}
	defer conn.Close()
	c, _, _, err := handshake(ctx, conn, net.JoinHostPort(addr, strconv.Itoa(port)), cfg)
	if c != nil {
		c.Close()
	}
	if got == nil {
		return "", "", errConnect
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(got))), ssh.FingerprintSHA256(got), nil
}

// handshake baut SSH auf conn auf, höchstens handshakeTimeout und nur solange ctx läuft.
func handshake(ctx context.Context, conn net.Conn, addr string, cfg *ssh.ClientConfig) (ssh.Conn, <-chan ssh.NewChannel, <-chan *ssh.Request, error) {
	conn.SetDeadline(time.Now().Add(handshakeTimeout))
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if !stop() && err == nil {
		c.Close()
		return nil, nil, nil, ctx.Err()
	}
	if err == nil {
		conn.SetDeadline(time.Time{})
	}
	return c, chans, reqs, err
}

func dialContext(ctx context.Context, addr string, port int) (net.Conn, error) {
	d := net.Dialer{Timeout: dialTimeout}
	return d.DialContext(ctx, "tcp", net.JoinHostPort(addr, strconv.Itoa(port)))
}

// connect öffnet eine SSH-Verbindung mit dem bestätigten Host-Schlüssel.
func connect(ctx context.Context, sec secretSource, h Host) (*ssh.Client, string, error) {
	if h.HostKey == "" {
		return nil, "", errHostKeyMissing
	}
	want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(h.HostKey))
	if err != nil {
		return nil, "", errHostKeyMissing
	}
	auth, pw, err := authFor(ctx, sec, h)
	if err != nil {
		return nil, "", err
	}
	changed := false
	cfg := &ssh.ClientConfig{
		User: h.User,
		Auth: auth,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if !bytes.Equal(key.Marshal(), want.Marshal()) {
				changed = true
				return errHostKeyChanged
			}
			return nil
		},
		Timeout: dialTimeout,
	}
	conn, err := dialContext(ctx, h.Address, h.Port)
	if err != nil {
		return nil, "", errConnect
	}
	c, chans, reqs, err := handshake(ctx, conn, net.JoinHostPort(h.Address, strconv.Itoa(h.Port)), cfg)
	if err != nil {
		conn.Close()
		if changed {
			return nil, "", errHostKeyChanged
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, "", errAuthFailed
		}
		return nil, "", errConnect
	}
	return ssh.NewClient(c, chans, reqs), pw, nil
}

// run führt ein Kommando aus; stdout und stderr gehen zusammen nach out (Ausgabe einer Aktion).
// stdin wird bei Bedarf geschrieben (sudo -S).
func run(ctx context.Context, c *ssh.Client, cmd, stdin string, out io.Writer) error {
	// stdout und stderr kommen aus zwei Goroutinen; ein gemeinsamer Puffer braucht eine Sperre.
	w := &lockedWriter{w: out}
	return runSplit(ctx, c, cmd, stdin, w, w)
}

// runSplit führt ein Kommando aus, stdout und stderr getrennt. Endet ctx, wird die Sitzung
// geschlossen.
func runSplit(ctx context.Context, c *ssh.Client, cmd, stdin string, out, errOut io.Writer) error {
	// Antwortet das Gerät nicht mehr, hilft nur, die ganze Verbindung zu schließen.
	stop := context.AfterFunc(ctx, func() { c.Close() })
	s, err := c.NewSession()
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return err
	}
	defer s.Close()
	if stdin != "" {
		s.Stdin = strings.NewReader(stdin)
	}
	s.Stdout = out
	s.Stderr = errOut
	done := make(chan error, 1)
	go func() { done <- s.Run(cmd) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		// Erst schließen und das Ende abwarten: danach schreibt niemand mehr in out.
		go s.Close() // schreibt auf die Verbindung und könnte selbst hängen
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			c.Close()
			<-done
		}
		return ctx.Err()
	}
}

// maxCapture begrenzt eine gelesene Ausgabe.
const maxCapture = 8 << 20

// limitedBuffer sammelt bis max Bytes, der Rest fällt still weg.
type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(b []byte) (int, error) {
	if room := l.max - l.Len(); room > 0 {
		l.Buffer.Write(b[:min(len(b), room)])
	}
	return len(b), nil
}

// capture führt ein Kommando aus und gibt stdout. Verweigert sudo, ist der Fehler errNoSudo;
// sonst zählt ein Fehlercode nur, wenn gar nichts herauskam.
func capture(ctx context.Context, c *ssh.Client, cmd, stdin string) (string, error) {
	out, errOut := &limitedBuffer{max: maxCapture}, &limitedBuffer{max: 16 << 10}
	err := runSplit(ctx, c, cmd, stdin, out, errOut)
	if err != nil && sudoRefused(errOut.String()) {
		return "", errNoSudo
	}
	if err != nil && (out.Len() == 0 || ctx.Err() != nil) {
		return "", err
	}
	return out.String(), nil
}

// sudoRefused erkennt an der Meldung, dass sudo den Befehl nicht ausgeführt hat.
func sudoRefused(msg string) bool {
	for _, s := range []string{"a password is required", "not in the sudoers", "incorrect password", "no password was provided", "is not allowed to", "may not run sudo", "sudo: not found", "sudo: command not found", "a terminal is required"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// sudoWrap setzt sudo vor ein Kommando: mit Kennwort-Anmeldung über -S (Kennwort auf stdin),
// sonst -n (verlangt eine Regel ohne Kennwort für diesen Benutzer). Für root ohne sudo.
func sudoWrap(h Host, pw, cmd string) (string, string) {
	if h.User == "root" {
		return "sh -c " + shQuote(cmd), ""
	}
	if pw != "" {
		return "LC_ALL=C sudo -S -p '' sh -c " + shQuote(cmd), pw + "\n"
	}
	return "LC_ALL=C sudo -n sh -c " + shQuote(cmd), ""
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(b)
}
