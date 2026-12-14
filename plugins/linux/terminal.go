package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

// Terminal im Browser: eine Shell auf einem Gerät, in einem Docker-Container oder in einem LXC,
// über die gewohnte SSH-Verbindung. Der Browser hängt per Websocket daran: binäre Nachrichten sind
// Tasten bzw. Ausgabe, Text ist JSON (Größe, Zustand).
//
// Die Sitzung gehört dem Plugin, nicht dem Websocket: reißt er ab (das Handy wechselt das Netz oder
// geht aus), läuft sie weiter, und derselbe Nutzer hängt sich binnen termGrace wieder an. Was getippt
// und ausgegeben wird, steht nur im Speicher und nie in einem Log; das Protokoll nennt nur, wer wo
// wann ein Terminal hatte.

const (
	termGrace   = 10 * time.Minute // so lange wartet eine Sitzung ohne Browser
	termIdle    = 12 * time.Hour   // ohne eine Taste ist danach Schluss, auch mit Browser
	termMax     = 12               // Sitzungen zugleich
	termReplay  = 256 << 10        // Ausgabe, die ein neu angehängter Browser nachgereicht bekommt
	termPending = 512 << 10        // ungesendete Ausgabe, ab der die Shell warten muss
	termPing    = 25 * time.Second // hält die Verbindung durch Proxys offen und bemerkt tote
)

var errTermLimit = errors.New("terminal_limit")

// termTarget ist, worin die Shell läuft: das Gerät selbst (Kind leer), ein Container (docker) oder
// ein LXC (lxc, Name ist die Nummer).
type termTarget struct {
	Kind string
	Name string
}

// command ist der Befehl hinter der Shell; leer heißt die Anmelde-Shell des Benutzers. sudo fragt
// hier im Terminal selbst nach dem Kennwort, wenn es eines will: das gespeicherte über die Eingabe zu
// schicken hieße, es am Bildschirm zu zeigen.
func (t termTarget) command(h Host, dockerDirect bool) (string, bool) {
	var cmd string
	switch t.Kind {
	case "":
		return "", t.Name == ""
	case "docker":
		if !validContainer.MatchString(t.Name) {
			return "", false
		}
		cmd = "exec docker exec -it -e TERM=xterm-256color " + shQuote(t.Name) + ` sh -c 'command -v bash >/dev/null 2>&1 && exec bash; exec sh'`
	case "lxc":
		id, err := strconv.Atoi(t.Name)
		if err != nil || !validGuest("lxc", id) {
			return "", false
		}
		cmd = "exec pct enter " + strconv.Itoa(id)
	default:
		return "", false
	}
	// Ohne LC_ALL=C aus pathPrefix: die Shell soll Umlaute können.
	cmd = "PATH=$PATH:/usr/local/bin:/usr/sbin:/sbin; export PATH; " + cmd
	if h.User == "root" || (t.Kind == "docker" && dockerDirect) {
		return "exec sh -c " + shQuote(cmd), true
	}
	return "exec sudo sh -c " + shQuote(cmd), true
}

func (t termTarget) label(h Host) string {
	if t.Kind == "" {
		return h.Name
	}
	return h.Name + " (" + t.Kind + " " + t.Name + ")"
}

// terminal ist eine laufende Sitzung.
type terminal struct {
	id     string
	uid    int64
	host   string
	target termTarget
	client *ssh.Client
	sess   *ssh.Session
	stdin  io.WriteCloser
	done   chan struct{}

	mu         sync.Mutex
	replay     []byte
	at         *viewer
	grace      *time.Timer
	cols, rows int
	lastKey    time.Time
	ended      map[string]any // letzte Nachricht, sobald die Shell zu Ende ist
}

// viewer ist ein angehängter Browser mit seiner noch nicht gesendeten Ausgabe.
type viewer struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    []byte
	end    map[string]any // letzte Nachricht
	closed bool
}

func newViewer(buf []byte) *viewer {
	v := &viewer{buf: buf}
	v.cond = sync.NewCond(&v.mu)
	return v
}

// push hängt Ausgabe an und wartet, solange der Browser nicht nachkommt: so bremst ein langsames
// Netz die Shell, statt den Speicher zu füllen.
func (v *viewer) push(b []byte) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for len(v.buf) > termPending && !v.closed {
		v.cond.Wait()
	}
	if !v.closed {
		v.buf = append(v.buf, b...)
		v.cond.Broadcast()
	}
}

// finish beendet den Browser nach allem, was noch aussteht, mit einer letzten Nachricht.
func (v *viewer) finish(end map[string]any) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.end == nil {
		v.end = end
	}
	v.cond.Broadcast()
}

func (v *viewer) close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	v.cond.Broadcast()
}

// next wartet auf Ausgabe oder das Ende.
func (v *viewer) next() (out []byte, end map[string]any, ok bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for len(v.buf) == 0 && v.end == nil && !v.closed {
		v.cond.Wait()
	}
	if v.closed {
		return nil, nil, false
	}
	out, v.buf = v.buf, nil
	v.cond.Broadcast()
	if len(out) > 0 {
		return out, nil, true
	}
	return nil, v.end, true
}

// Write nimmt die Ausgabe der Shell entgegen.
func (t *terminal) Write(b []byte) (int, error) {
	t.mu.Lock()
	t.replay = append(t.replay, b...)
	if n := len(t.replay) - termReplay; n > 0 {
		t.replay = append([]byte(nil), t.replay[n:]...)
	}
	v := t.at
	t.mu.Unlock()
	if v != nil {
		v.push(b)
	}
	return len(b), nil
}

// attach hängt einen Browser an; ein anderer, der noch hängt, wird abgelöst.
func (t *terminal) attach() *viewer {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.grace != nil {
		t.grace.Stop()
		t.grace = nil
	}
	if t.at != nil {
		t.at.finish(map[string]any{"type": "taken"})
	}
	t.at = newViewer(append([]byte(nil), t.replay...))
	if t.ended != nil {
		t.at.finish(t.ended)
	}
	return t.at
}

func (t *terminal) detach(v *viewer) {
	v.close()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at == v {
		t.at = nil
		if t.ended == nil {
			t.grace = time.AfterFunc(termGrace, t.kill)
		}
	}
}

func (t *terminal) kill() { t.client.Close() }

// resize setzt die Größe. redraw lässt Programme, die den ganzen Schirm zeichnen, nach dem Anhängen
// neu zeichnen: dafür muss sich die Größe kurz ändern.
func (t *terminal) resize(cols, rows int, redraw bool) {
	if cols < 2 || rows < 2 || cols > 1000 || rows > 1000 {
		return
	}
	t.mu.Lock()
	same := t.cols == cols && t.rows == rows
	t.cols, t.rows = cols, rows
	t.mu.Unlock()
	if same && !redraw {
		return
	}
	if same {
		t.sess.WindowChange(rows-1, cols)
	}
	t.sess.WindowChange(rows, cols)
}

// terminals hält die Sitzungen aller Geräte.
type terminals struct {
	mu   sync.Mutex
	list map[string]*terminal
}

func (ts *terminals) find(id string, uid int64, host string) *terminal {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if t := ts.list[id]; t != nil && t.uid == uid && t.host == host {
		return t
	}
	return nil
}

// closeHost beendet alle Sitzungen eines Geräts (es wurde entfernt oder geändert).
func (ts *terminals) closeHost(host string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for _, t := range ts.list {
		if t.host == host {
			t.kill()
		}
	}
}

// startTerminal öffnet eine neue Sitzung.
func (m *monitor) startTerminal(ctx context.Context, h Host, target termTarget, cols, rows int, user ferrumnix.Claims, audit func(context.Context, ferrumnix.Claims, string) error) (*terminal, error) {
	cmd, ok := target.command(h, m.dockerDirect(h))
	if !ok {
		return nil, errBadAction
	}
	if cols < 2 || rows < 2 || cols > 1000 || rows > 1000 {
		cols, rows = 80, 24
	}
	m.terms.mu.Lock()
	full := len(m.terms.list) >= termMax
	m.terms.mu.Unlock()
	if full {
		return nil, errTermLimit
	}
	s, err := m.dial(ctx, h)
	if err != nil {
		return nil, err
	}
	// Schweigt das Gerät beim Öffnen, endet der Versuch mit der Verbindung.
	stuck := time.AfterFunc(handshakeTimeout, func() { s.c.Close() })
	defer stuck.Stop()
	sess, err := s.c.NewSession()
	if err != nil {
		s.Close()
		return nil, errConnect
	}
	b := make([]byte, 16)
	rand.Read(b)
	t := &terminal{id: hex.EncodeToString(b), uid: user.UserID, host: h.ID, target: target, client: s.c, sess: sess, done: make(chan struct{}), cols: cols, rows: rows, lastKey: time.Now()}
	t.stdin, err = sess.StdinPipe()
	if err == nil {
		sess.Stdout, sess.Stderr = t, t
		err = sess.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200})
	}
	if err == nil {
		if cmd == "" {
			err = sess.Shell()
		} else {
			err = sess.Start(cmd)
		}
	}
	if err != nil {
		s.Close()
		return nil, errors.New("no terminal: " + err.Error())
	}
	m.terms.mu.Lock()
	if m.terms.list == nil {
		m.terms.list = map[string]*terminal{}
	}
	m.terms.list[t.id] = t
	m.terms.mu.Unlock()
	note := func(what string) {
		if audit != nil {
			audit(context.WithoutCancel(ctx), user, "terminal on "+target.label(h)+" "+what)
		}
	}
	go t.watch()
	go func() {
		err := sess.Wait()
		close(t.done)
		s.Close()
		m.terms.mu.Lock()
		delete(m.terms.list, t.id)
		m.terms.mu.Unlock()
		end := map[string]any{"type": "end", "code": 0}
		var ee *ssh.ExitError
		if errors.As(err, &ee) {
			end["code"] = ee.ExitStatus()
		} else if err != nil {
			end["lost"] = true // Verbindung zum Gerät weg oder beendet
		}
		t.mu.Lock()
		if t.grace != nil {
			t.grace.Stop()
		}
		t.ended = end
		v := t.at
		t.mu.Unlock()
		if v != nil {
			v.finish(end)
		}
		note("closed")
	}()
	note("opened")
	return t, nil
}

// watch beendet die Sitzung, wenn das Gerät nicht mehr antwortet oder niemand mehr tippt.
func (t *terminal) watch() {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-t.done:
			return
		case <-tick.C:
		}
		t.mu.Lock()
		idle := time.Since(t.lastKey) > termIdle
		t.mu.Unlock()
		alive := make(chan error, 1)
		go func() {
			_, _, err := t.client.SendRequest("keepalive@openssh.com", true, nil)
			alive <- err
		}()
		select {
		case err := <-alive:
			if err != nil || idle {
				t.kill()
				return
			}
		case <-time.After(20 * time.Second):
			t.kill()
			return
		}
	}
}

// termMessage ist eine Nachricht des Browsers.
type termMessage struct {
	Type string `json:"type"` // resize, close
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// serveTerminal bedient einen Websocket: hängt ihn an eine laufende Sitzung (session) oder öffnet eine
// neue. Fehler gehen als Nachricht hinaus, weil der Browser die Antwort auf einen gescheiterten
// Aufbau nicht zeigt.
func (a *api) serveTerminal(w http.ResponseWriter, r *http.Request, h Host) {
	user, _ := ferrumnix.UserFrom(r.Context())
	if user.UserID == 0 {
		ferrumnix.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	// Die Herkunft hat der Kern geprüft und die Kopfzeile entfernt.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	send := func(v any) error {
		b, _ := json.Marshal(v)
		wctx, done := context.WithTimeout(ctx, 20*time.Second)
		defer done()
		return c.Write(wctx, websocket.MessageText, b)
	}
	q := r.URL.Query()
	num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	t := a.mon.terms.find(q.Get("session"), user.UserID, h.ID)
	resumed := t != nil
	if t == nil {
		octx, done := context.WithTimeout(ctx, detailTimeout)
		t, err = a.mon.startTerminal(octx, h, termTarget{Kind: q.Get("kind"), Name: q.Get("name")}, num("cols"), num("rows"), user, a.core.Audit)
		done()
		if err != nil {
			code := errCode(err)
			if errors.Is(err, errTermLimit) {
				code = errTermLimit.Error()
			} else if code == "probe_failed" {
				code = "terminal_failed"
			}
			send(map[string]any{"type": "error", "error": code})
			c.Close(websocket.StatusNormalClosure, "")
			return
		}
	}
	v := t.attach()
	defer t.detach(v)
	if send(map[string]any{"type": "ready", "id": t.id, "resumed": resumed}) != nil {
		return
	}
	if resumed {
		t.resize(num("cols"), num("rows"), true)
	}
	go func() {
		defer cancel()
		for {
			out, end, ok := v.next()
			if !ok {
				return
			}
			if end != nil {
				if send(end) == nil {
					c.Close(websocket.StatusNormalClosure, "")
				}
				return
			}
			wctx, done := context.WithTimeout(ctx, 20*time.Second)
			err := c.Write(wctx, websocket.MessageBinary, out)
			done()
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		tick := time.NewTicker(termPing)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			pctx, done := context.WithTimeout(ctx, 20*time.Second)
			err := c.Ping(pctx)
			done()
			if err != nil {
				return
			}
		}
	}()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		if typ == websocket.MessageBinary {
			t.mu.Lock()
			t.lastKey = time.Now()
			t.mu.Unlock()
			if _, err := t.stdin.Write(b); err != nil {
				// Die Shell ist zu Ende; die letzte Nachricht schickt der Sender.
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
				}
				return
			}
			continue
		}
		var m termMessage
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Type {
		case "resize":
			t.resize(m.Cols, m.Rows, false)
		case "close":
			t.kill()
		}
	}
}
