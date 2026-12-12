package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"github.com/coder/websocket"
)

// Gegen einen echten SSH-Server: FTX_REAL_SSH=<benutzer>@127.0.0.1:<port>, FTX_REAL_KEY=<schlüsseldatei>.
// FTX_REAL_TARGET wahlweise docker/<name>.
func TestTerminalReal(t *testing.T) {
	where := os.Getenv("FTX_REAL_SSH")
	if where == "" {
		t.Skip("FTX_REAL_SSH not set")
	}
	user, addr, _ := strings.Cut(where, "@")
	ip, p, _ := strings.Cut(addr, ":")
	port, _ := strconv.Atoi(p)
	key, err := os.ReadFile(os.Getenv("FTX_REAL_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	line, _, err := scanHostKey(ctx, ip, port)
	if err != nil {
		t.Fatal(err)
	}
	core := &auditCore{fakeCore: &fakeCore{secrets: map[string]string{"ssh": string(key)}, tiles: map[string]any{}}}
	dir := t.TempDir()
	hosts, _ := openHosts(dir)
	mon := newMonitor(dir, hosts, core, slog.New(slog.DiscardHandler))
	hosts.add(Host{ID: "a", Name: "A", Address: ip, Port: port, User: user, Auth: "key", HostKey: line})
	h := (&api{hosts: hosts, mon: mon, core: core}).Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(ferrumnix.WithUser(r.Context(), ferrumnix.Claims{UserID: 1, Admin: true})))
	}))
	defer srv.Close()
	kind, name, _ := strings.Cut(os.Getenv("FTX_REAL_TARGET"), "/")
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/hosts/a/terminal?cols=101&rows=33&kind="+kind+"&name="+name, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.SetReadLimit(8 << 20)
	var out strings.Builder
	wait := func(want string) {
		for !strings.Contains(out.String(), want) {
			typ, b, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("waiting for %q: %v\n%s", want, err, out.String())
			}
			out.Write(b)
			if typ == websocket.MessageText {
				out.WriteString("\n")
			}
		}
	}
	typ := func(s string) { c.Write(ctx, websocket.MessageBinary, []byte(s)) }
	wait(`"ready"`)
	typ("stty size; echo term=$TERM; printf 'ä€\\n' | wc -c\r")
	wait("33 101")
	wait("term=xterm-256color")
	b, _ := json.Marshal(termMessage{Type: "resize", Cols: 120, Rows: 40})
	c.Write(ctx, websocket.MessageText, b)
	time.Sleep(300 * time.Millisecond)
	typ("stty size\r")
	wait("40 120")
	typ("sleep 100\r")
	time.Sleep(300 * time.Millisecond)
	typ("\x03")
	typ("echo $((40+2))end; whoami; hostname\r")
	wait("42end")
	typ("exit 7\r")
	wait(`"end"`)
	t.Log(out.String())
	if !strings.Contains(out.String(), `"code":7`) {
		t.Error("exit code lost")
	}
}
