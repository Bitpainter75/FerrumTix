package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
	"golang.org/x/crypto/ssh"
)

const sampleApt = `kernel=6.8.0-49-generic
arch=x86_64
hostname=nas
os=Ubuntu 24.04.1 LTS
osid=ubuntu
uptime=1036800.55 2073000.00
load=0.42 0.30 0.25
cpus=4
memtotal=8287305728
memavail=5287305728
swaptotal=2147479552
swapfree=2147479552
disk=/|101203873792|41203873792|55000000000
disk=/srv/data|4000000000000|3700000000000|300000000000
disk=/|1|1|0
pkg=apt
updates=12
security=3
reboot=1
failed=smartd.service
sudo=1
garbage line
`

func TestParseProbe(t *testing.T) {
	p := parseProbe(sampleApt)
	if p.OS != "Ubuntu 24.04.1 LTS" || p.Kernel != "6.8.0-49-generic" || p.UptimeSec != 1036800 || p.CPUs != 4 {
		t.Fatalf("basics: %+v", p)
	}
	if len(p.Load) != 3 || p.Load[0] != 0.42 {
		t.Fatalf("load %v", p.Load)
	}
	if len(p.Disks) != 2 || p.Disks[1].UsedPct() != 92 {
		t.Fatalf("disks %+v", p.Disks)
	}
	if p.Pkg != "apt" || p.Updates != 12 || p.Security != 3 || !p.Reboot || !p.Sudo {
		t.Fatalf("packages %+v", p)
	}
	if len(p.Failed) != 1 || p.Failed[0] != "smartd.service" {
		t.Fatalf("failed %v", p.Failed)
	}
	st := Status{Online: true, Checked: time.Now(), Probe: &p}
	if st.level() != "warning" {
		t.Fatalf("level %s", st.level())
	}
	if d := tileDetail(st); !strings.Contains(d, "disk 92 %") || !strings.Contains(d, "12 updates") || !strings.Contains(d, "reboot") {
		t.Fatalf("tile detail %q", d)
	}
}

func TestHostNormalize(t *testing.T) {
	h := Host{Name: "Übungs Server", Address: "192.168.1.5", User: "anna"}
	if err := h.normalize(); err != nil || h.ID != "uebungs-server" || h.Port != 22 || h.Auth != "key" {
		t.Fatalf("%v %+v", err, h)
	}
	for _, bad := range []Host{
		{Name: "x", Address: "a b", User: "u"},
		{Name: "x", Address: "h", User: "u; rm -rf /"},
		{Name: "x", Address: "h", User: "u", Port: 70000},
		{Name: "x", Address: "h", User: "u", Auth: "magic"},
		{Name: "", Address: "h", User: "u"},
	} {
		if bad.normalize() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestSudoWrap(t *testing.T) {
	cmd, in := sudoWrap(Host{User: "pat"}, "", "apt-get update")
	if cmd != "sudo -n sh -c 'apt-get update'" || in != "" {
		t.Fatal(cmd)
	}
	cmd, in = sudoWrap(Host{User: "pat"}, "geheim", "echo 'x'")
	if cmd != `sudo -S -p '' sh -c 'echo '\''x'\'''` || in != "geheim\n" {
		t.Fatal(cmd, in)
	}
	cmd, _ = sudoWrap(Host{User: "root"}, "", "reboot")
	if cmd != "sh -c 'reboot'" {
		t.Fatal(cmd)
	}
}

func TestHostStore(t *testing.T) {
	dir := t.TempDir()
	s, err := openHosts(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := Host{ID: "nas", Name: "NAS", Address: "10.0.0.2", Port: 22, User: "admin", Auth: "key"}
	if err := s.add(h); err != nil || s.add(h) != errHostExists {
		t.Fatal("add")
	}
	s2, _ := openHosts(dir)
	if got, ok := s2.get("nas"); !ok || got.Address != "10.0.0.2" {
		t.Fatal("reload")
	}
	if s2.remove("nas") != nil || s2.remove("nas") != errHostMissing {
		t.Fatal("remove")
	}
}

// --- SSH gegen einen Testserver im Prozess ---

// fakeCore liefert Zugänge und merkt sich Hinweise und Kacheln.
type fakeCore struct {
	mu      sync.Mutex
	secrets map[string]string
	notes   []ferrumnix.Note
	tiles   map[string]any
}

func (f *fakeCore) Secret(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.secrets[name]
	if !ok {
		return "", ferrumnix.ErrNotFound
	}
	return v, nil
}
func (f *fakeCore) Notify(_ context.Context, n ferrumnix.Note) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notes = append(f.notes, n)
	return nil
}
func (f *fakeCore) SetTile(_ context.Context, tile string, data any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tiles[tile] = data
	return nil
}

// testSSHD ist ein SSH-Server für Tests: nimmt genau einen Schlüssel oder ein Kennwort an und
// führt Befehle mit /bin/sh auf diesem Rechner aus (stdin weitergereicht).
func testSSHD(t *testing.T, allow ssh.PublicKey, password string) (addr string, port int, hostKey ssh.PublicKey) {
	t.Helper()
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if allow != nil && string(k.Marshal()) == string(allow.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if password != "" && string(p) == password {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveConn(c, cfg)
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", a.Port, signer.PublicKey()
}

func serveConn(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		c.Close()
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, creqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for r := range creqs {
				if r.Type != "exec" {
					r.Reply(false, nil)
					continue
				}
				n := binary.BigEndian.Uint32(r.Payload[:4])
				cmdline := string(r.Payload[4 : 4+n])
				r.Reply(true, nil)
				cmd := exec.Command("/bin/sh", "-c", cmdline)
				cmd.Stdin = ch
				cmd.Stdout = ch
				cmd.Stderr = ch.Stderr()
				err := cmd.Run()
				code := 0
				if ee, ok := err.(*exec.ExitError); ok {
					code = ee.ExitCode()
				}
				status := make([]byte, 4)
				binary.BigEndian.PutUint32(status, uint32(code))
				ch.SendRequest("exit-status", false, status)
				return
			}
		}()
	}
}

func TestProbeOverSSH(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "test")
	sshPub, _ := ssh.NewPublicKey(pub)
	addr, port, hostKey := testSSHD(t, sshPub, "s3cret")

	core := &fakeCore{secrets: map[string]string{"ssh": string(pem.EncodeToMemory(block)), "password:pw": "s3cret"}, tiles: map[string]any{}}
	dir := t.TempDir()
	hosts, _ := openHosts(dir)
	mon := newMonitor(dir, hosts, core, slog.New(slog.DiscardHandler))
	ctx := context.Background()

	// Host-Schlüssel abfragen wie beim Anlegen.
	line, fp, err := scanHostKey(ctx, addr, port)
	if err != nil || !strings.HasPrefix(fp, "SHA256:") || fp != ssh.FingerprintSHA256(hostKey) {
		t.Fatalf("scan: %v %s", err, fp)
	}
	h := Host{ID: "local", Name: "Local", Address: addr, Port: port, User: "test", Auth: "key", HostKey: line}
	hosts.add(h)

	st := mon.check(ctx, h)
	if !st.Online || st.Probe == nil || st.Probe.Kernel == "" || st.Probe.MemTotal == 0 || st.Probe.UptimeSec == 0 {
		t.Fatalf("probe over ssh: %+v %+v", st, st.Probe)
	}
	t.Logf("probe of this machine: os=%q pkg=%q updates=%d disks=%d reboot=%v", st.Probe.OS, st.Probe.Pkg, st.Probe.Updates, len(st.Probe.Disks), st.Probe.Reboot)

	// Kennwort-Anmeldung.
	hp := Host{ID: "pw", Name: "PW", Address: addr, Port: port, User: "test", Auth: "password", HostKey: line}
	if st := mon.check(ctx, hp); !st.Online {
		t.Fatalf("password login: %+v", st)
	}

	// Falscher Host-Schlüssel: keine Verbindung, kein Hinweis "nicht erreichbar".
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	op, _ := ssh.NewSignerFromKey(other)
	bad := h
	bad.HostKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(op.PublicKey())))
	if st := mon.check(ctx, bad); st.Online || st.Error != "host_key_changed" {
		t.Fatalf("changed host key: %+v", st)
	}

	// Falscher Schlüssel: Anmeldung schlägt fehl.
	_, wrong, _ := ed25519.GenerateKey(rand.Reader)
	wb, _ := ssh.MarshalPrivateKey(wrong, "wrong")
	core.secrets["ssh:local"] = string(pem.EncodeToMemory(wb))
	if st := mon.check(ctx, h); st.Error != "auth_failed" {
		t.Fatalf("wrong key: %+v", st)
	}
	delete(core.secrets, "ssh:local")

	// Ausfall wird einmal gemeldet, die Wiederkehr auch.
	mon.check(ctx, h)
	down := h
	down.Port = freePort(t)
	mon.check(ctx, down)
	mon.check(ctx, down)
	mon.check(ctx, h)
	kinds := []string{}
	for _, n := range core.notes {
		kinds = append(kinds, n.Kind)
	}
	if strings.Join(kinds, ",") != "host_down,host_up" && !strings.Contains(strings.Join(kinds, ","), "host_down,host_up") {
		t.Fatalf("notes %v", kinds)
	}

	// Aktion mit Ausgabe: "Updates suchen" auf einem Gerät ohne bekannte Paketverwaltung lehnt ab,
	// ein Neustart wird hier nicht ausgeführt. Stattdessen ein harmloser Lauf über sudoWrap als root.
	if _, err := mon.startAction(h, "format", ferrumnix.Claims{}, nil); err != errBadAction {
		t.Fatalf("bad action: %v", err)
	}
	c, _, err := connect(ctx, core, h)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := &actionRun{}
	cmd, in := sudoWrap(Host{User: "root"}, "", "echo hello from $(uname -s)")
	if err := run(ctx, c, cmd, in, r); err != nil || !strings.Contains(r.out.String(), "hello from Linux") {
		t.Fatalf("run: %v %q", err, r.out.String())
	}

	// Kachel.
	if _, err := mon.refreshAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := core.tiles["status"]; !ok {
		t.Fatal("tile not published")
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

var _ = io.Discard
var _ = strconv.Itoa
