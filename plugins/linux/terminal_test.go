package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

func TestTerminalCommand(t *testing.T) {
	root, user := Host{User: "root"}, Host{User: "ben"}
	for _, x := range []struct {
		h      Host
		t      termTarget
		direct bool
		has    string
		ok     bool
	}{
		{user, termTarget{}, false, "", true},
		{user, termTarget{Kind: "docker", Name: "web-1"}, false, "exec sudo sh -c ", true},
		{user, termTarget{Kind: "docker", Name: "web-1"}, true, "exec sh -c ", true},
		{user, termTarget{Kind: "lxc", Name: "101"}, true, "exec sudo sh -c ", true},
		{root, termTarget{Kind: "lxc", Name: "101"}, false, "exec sh -c ", true},
		{root, termTarget{Kind: "docker", Name: "x; reboot"}, false, "", false},
		{root, termTarget{Kind: "docker", Name: "--privileged"}, false, "", false},
		{root, termTarget{Kind: "lxc", Name: "101; reboot"}, false, "", false},
		{root, termTarget{Kind: "lxc", Name: "5"}, false, "", false},
		{root, termTarget{Kind: "qemu", Name: "101"}, false, "", false},
		{root, termTarget{Name: "x"}, false, "", false},
	} {
		cmd, ok := x.t.command(x.h, x.direct)
		if ok != x.ok || !strings.HasPrefix(cmd, x.has) || (x.has == "" && cmd != "") {
			t.Errorf("%+v: %q %v", x, cmd, ok)
		}
	}
}

// echoShell ist ein SSH-Server, dessen Shell alles wiederholt; "big" schreibt 2 MB, "q" beendet mit 3.
// sizes sammelt die gemeldeten Größen.
func echoShell(t *testing.T, key ssh.PublicKey) (port int, hostKey ssh.PublicKey, sizes func() []string) {
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) != string(key.Marshal()) {
			return nil, io.EOF
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var seen []string
	serve := func(ch ssh.Channel, reqs <-chan *ssh.Request) {
		for r := range reqs {
			switch r.Type {
			case "window-change":
				mu.Lock()
				seen = append(seen, string([]byte{byte('0' + binary.BigEndian.Uint32(r.Payload)/10), 'x', byte('0' + binary.BigEndian.Uint32(r.Payload[4:])/10)}))
				mu.Unlock()
			case "shell":
				r.Reply(true, nil)
				go func() {
					defer ch.Close()
					b := make([]byte, 1024)
					for {
						n, err := ch.Read(b)
						if err != nil {
							return
						}
						switch string(b[:n]) {
						case "q":
							ch.SendRequest("exit-status", false, []byte{0, 0, 0, 3})
							return
						case "big":
							ch.Write([]byte(strings.Repeat("x", 2<<20) + "END"))
						default:
							ch.Write(b[:n])
						}
					}
				}()
				continue
			}
			r.Reply(true, nil)
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					ch, creqs, _ := nc.Accept()
					go serve(ch, creqs)
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, signer.PublicKey(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

type auditCore struct {
	*fakeCore
	mu    sync.Mutex
	notes []string
}

func (a *auditCore) SetSecret(context.Context, string, string) error { return nil }
func (a *auditCore) DeleteSecret(context.Context, string) error      { return nil }
func (a *auditCore) Audit(_ context.Context, _ ferrumnix.Claims, d string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.notes = append(a.notes, d)
	return nil
}

func TestTerminalSession(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "test")
	sshPub, _ := ssh.NewPublicKey(pub)
	port, hostKey, sizes := echoShell(t, sshPub)
	core := &auditCore{fakeCore: &fakeCore{secrets: map[string]string{"ssh": string(pem.EncodeToMemory(block))}, tiles: map[string]any{}}}
	dir := t.TempDir()
	hosts, _ := openHosts(dir)
	mon := newMonitor(dir, hosts, core, slog.New(slog.DiscardHandler))
	hosts.add(Host{ID: "a", Name: "A", Address: "127.0.0.1", Port: port, User: "root", Auth: "key", HostKey: string(ssh.MarshalAuthorizedKey(hostKey))})
	h := (&api{hosts: hosts, mon: mon, core: core}).Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := int64(1)
		if r.URL.Query().Get("as") == "2" {
			uid = 2
		}
		h.ServeHTTP(w, r.WithContext(ferrumnix.WithUser(r.Context(), ferrumnix.Claims{UserID: uid, Admin: true})))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dial := func(query string) *websocket.Conn {
		c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/hosts/a/terminal?cols=80&rows=40&"+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadLimit(8 << 20)
		return c
	}
	text := func(c *websocket.Conn) map[string]any {
		typ, b, err := c.Read(ctx)
		var m map[string]any
		if err != nil || typ != websocket.MessageText || json.Unmarshal(b, &m) != nil {
			t.Fatalf("%v %v %.80q", err, typ, b)
		}
		return m
	}
	until := func(c *websocket.Conn, end string) string {
		var out strings.Builder
		for !strings.HasSuffix(out.String(), end) {
			typ, b, err := c.Read(ctx)
			if err != nil || typ != websocket.MessageBinary {
				t.Fatalf("%v %v %.80q after %d", err, typ, b, out.Len())
			}
			out.Write(b)
		}
		return out.String()
	}
	write := func(c *websocket.Conn, s string) {
		if err := c.Write(ctx, websocket.MessageBinary, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}

	c := dial("")
	ready := text(c)
	if ready["type"] != "ready" || ready["resumed"] != false {
		t.Fatalf("%v", ready)
	}
	write(c, "hello")
	until(c, "hello")
	c.CloseNow() // das Netz reißt ab

	// Fremde hängen sich nicht an: sie bekommen eine eigene Sitzung.
	id := ready["id"].(string)
	other := dial("as=2&session=" + id)
	if m := text(other); m["resumed"] != false || m["id"] == id {
		t.Fatalf("foreign session %v", m)
	}
	other.Write(ctx, websocket.MessageText, []byte(`{"type":"close"}`))
	if m := text(other); m["type"] != "end" {
		t.Fatalf("%v", m)
	}

	// Wieder da: dieselbe Sitzung, die Ausgabe kommt noch einmal, das Programm zeichnet neu.
	c = dial("session=" + id)
	if m := text(c); m["resumed"] != true || m["id"] != id {
		t.Fatalf("not resumed: %v", m)
	}
	if got := until(c, "hello"); got != "hello" {
		t.Fatalf("replay %q", got)
	}
	// Ein zweites Fenster übernimmt; das erste erfährt es.
	c2 := dial("session=" + id)
	if m := text(c2); m["resumed"] != true {
		t.Fatalf("%v", m)
	}
	until(c2, "hello")
	if m := text(c); m["type"] != "taken" {
		t.Fatalf("%v", m)
	}
	c2.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":90,"rows":30}`))
	write(c2, "big")
	if n := len(until(c2, "END")); n != 2<<20+3 {
		t.Fatalf("lost output: %d", n)
	}
	if s := strings.Join(sizes(), " "); !strings.Contains(s, "8x3 8x4") || !strings.HasSuffix(s, "9x3") {
		t.Fatalf("sizes %s", s)
	}
	write(c2, "q")
	if m := text(c2); m["type"] != "end" || m["code"] != 3.0 {
		t.Fatalf("%v", m)
	}

	c = dial("kind=docker&name=--help")
	if m := text(c); m["error"] != "bad_action" {
		t.Fatalf("%v", m)
	}
	// Das Gerät wird entfernt: seine Sitzungen enden.
	c = dial("")
	text(c)
	mon.terms.closeHost("a")
	if m := text(c); m["type"] != "end" || m["lost"] != true {
		t.Fatalf("%v", m)
	}
	for i := 0; ; i++ {
		core.mu.Lock()
		n := strings.Join(core.notes, "|")
		core.mu.Unlock()
		if strings.Count(n, "terminal on A opened") == 3 && strings.Count(n, "terminal on A closed") == 3 {
			break
		}
		if i > 100 {
			t.Fatal(n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	mon.terms.mu.Lock()
	defer mon.terms.mu.Unlock()
	if len(mon.terms.list) != 0 {
		t.Fatalf("%d sessions left", len(mon.terms.list))
	}
}
