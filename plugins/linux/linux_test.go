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
raid=md2|raid5|UU_U
zpool=tank|1000|500|ONLINE
pve=8.2.7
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
	if st.level(defaultAlerts) != "error" { // der Verbund ist beeinträchtigt
		t.Fatalf("level %s", st.level(defaultAlerts))
	}
	if p.Raids[0].OK || p.Raids[1].OK != true || p.PVE != "8.2.7" {
		t.Fatalf("raids %+v pve %q", p.Raids, p.PVE)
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
	if cmd != "LC_ALL=C sudo -n sh -c 'apt-get update'" || in != "" {
		t.Fatal(cmd)
	}
	cmd, in = sudoWrap(Host{User: "pat"}, "geheim", "echo 'x'")
	if cmd != `LC_ALL=C sudo -S -p '' sh -c 'echo '\''x'\'''` || in != "geheim\n" {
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

func (f *fakeCore) DeleteTile(_ context.Context, tile string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.tiles, tile)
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

	st := mon.check(ctx, h, false)
	if !st.Online || st.Probe == nil || st.Probe.Kernel == "" || st.Probe.MemTotal == 0 || st.Probe.UptimeSec == 0 {
		t.Fatalf("probe over ssh: %+v %+v", st, st.Probe)
	}
	t.Logf("probe of this machine: os=%q pkg=%q updates=%d disks=%d reboot=%v", st.Probe.OS, st.Probe.Pkg, st.Probe.Updates, len(st.Probe.Disks), st.Probe.Reboot)

	time.Sleep(1100 * time.Millisecond)
	if st = mon.check(ctx, h, false); st.Probe.CPUPct == nil {
		t.Fatalf("no cpu usage: %+v", st.Probe)
	}
	if v, _ := mon.history.view("local", time.Now(), "day"); v.Series["cpu"] == nil || v.Series["mem"] == nil {
		t.Fatalf("history %+v", v.Series)
	}
	t.Logf("cpu %.1f, interface %q", *st.Probe.CPUPct, st.Probe.NetIf)

	// Updates und Einzelheiten dieses Rechners: die Skripte müssen auf einer echten Shell laufen.
	if err := mon.countUpdates(ctx, h, false); err != nil || mon.get("local").UpdatesChecked.IsZero() {
		t.Fatalf("updates: %v", err)
	}
	hw, err := mon.details(ctx, h, "hardware")
	if err != nil || hw.(Hardware).Memory == 0 || hw.(Hardware).Threads == 0 {
		t.Fatalf("hardware: %v %+v", err, hw)
	}
	t.Logf("hardware: %+v", hw)
	pr, err := mon.details(ctx, h, "processes")
	if err != nil || pr.(Processes).Total < 2 || pr.(Processes).Items[0].Command == "" {
		t.Fatalf("processes: %v %+v", err, pr)
	}
	t.Logf("processes: %d, first %+v", pr.(Processes).Total, pr.(Processes).Items[0])
	sv, err := mon.details(ctx, h, "services")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("services: %+v", sv.(Services).Versions)
	if _, err := mon.details(ctx, h, "passwd"); err != errBadAction {
		t.Fatalf("unknown part: %v", err)
	}

	// Kennwort-Anmeldung.
	hp := Host{ID: "pw", Name: "PW", Address: addr, Port: port, User: "test", Auth: "password", HostKey: line}
	if st := mon.check(ctx, hp, false); !st.Online {
		t.Fatalf("password login: %+v", st)
	}

	// Falscher Host-Schlüssel: keine Verbindung, kein Hinweis "nicht erreichbar".
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	op, _ := ssh.NewSignerFromKey(other)
	bad := h
	bad.HostKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(op.PublicKey())))
	if st := mon.check(ctx, bad, false); st.Online || st.Error != "host_key_changed" {
		t.Fatalf("changed host key: %+v", st)
	}

	// Falscher Schlüssel: Anmeldung schlägt fehl.
	_, wrong, _ := ed25519.GenerateKey(rand.Reader)
	wb, _ := ssh.MarshalPrivateKey(wrong, "wrong")
	core.secrets["ssh:local"] = string(pem.EncodeToMemory(wb))
	if st := mon.check(ctx, h, false); st.Error != "auth_failed" {
		t.Fatalf("wrong key: %+v", st)
	}
	delete(core.secrets, "ssh:local")

	// Ausfall wird einmal gemeldet, die Wiederkehr auch.
	mon.check(ctx, h, false)
	down := h
	down.Port = freePort(t)
	mon.check(ctx, down, false)
	mon.now = func() time.Time { return time.Now().Add(time.Minute) }
	mon.check(ctx, down, false)
	mon.now = time.Now
	mon.check(ctx, h, false)
	kinds := []string{}
	for _, n := range core.notes {
		kinds = append(kinds, n.Kind)
	}
	if strings.Join(kinds, ",") != "host_down,host_up" && !strings.Contains(strings.Join(kinds, ","), "host_down,host_up") {
		t.Fatalf("notes %v", kinds)
	}

	// Aktion mit Ausgabe: "Updates suchen" auf einem Gerät ohne bekannte Paketverwaltung lehnt ab,
	// ein Neustart wird hier nicht ausgeführt. Stattdessen ein harmloser Lauf über sudoWrap als root.
	if _, err := mon.startAction(h, actionRequest{Action: "format"}, ferrumnix.Claims{}, nil); err != errBadAction {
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
	if _, err := mon.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := core.tiles["server:local"]; !ok {
		t.Fatal("tile not published")
	}
	hosts.setTile("local", TileConfig{Hidden: true}, false)
	mon.publishTile(ctx, h)
	if _, ok := core.tiles["server:local"]; ok {
		t.Fatal("hidden tile still there")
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

func TestCommands(t *testing.T) {
	apt, dsm := &Probe{Pkg: "apt"}, &Probe{Pkg: "dsm"}
	for _, c := range []struct {
		r    actionRequest
		p    *Probe
		want string // leer: abgelehnt
	}{
		{actionRequest{Action: "autoremove"}, apt, "DEBIAN_FRONTEND=noninteractive apt-get -y autoremove"},
		{actionRequest{Action: "autoremove"}, &Probe{Pkg: "zypper"}, ""},
		{actionRequest{Action: "upgrade"}, dsm, ""},
		{actionRequest{Action: "refresh"}, nil, ""},
		{actionRequest{Action: "container.stop", Name: "web-1"}, apt, "docker stop 'web-1'"},
		{actionRequest{Action: "container.stop", Name: "web; reboot"}, apt, ""},
		{actionRequest{Action: "shutdown"}, apt, "systemctl poweroff || shutdown -h now"},
		{actionRequest{Action: "container.stop", Name: "--help"}, apt, ""},
		{actionRequest{Action: "container.kill", Name: "web"}, apt, ""},
		{actionRequest{Action: "guest.shutdown", Type: "lxc", ID: 101}, apt, "pct shutdown 101 --timeout 180"},
		{actionRequest{Action: "guest.start", Type: "qemu", ID: 7}, apt, ""},
		{actionRequest{Action: "guest.start", Type: "host", ID: 101}, apt, ""},
		{actionRequest{Action: "guest.snapshot", Type: "qemu", ID: 100, Name: "vor_update"}, apt, "qm snapshot 100 'vor_update' --description 'FerrumNix'"},
		{actionRequest{Action: "guest.rollback", Type: "qemu", ID: 100, Name: "current"}, apt, ""},
		{actionRequest{Action: "guest.rollback", Type: "qemu", ID: 100, Name: "a b"}, apt, ""},
		{actionRequest{Action: "guest.backup", Type: "qemu", ID: 100, Storage: "nas"}, apt, "vzdump 100 --mode snapshot --compress zstd --storage 'nas'"},
		{actionRequest{Action: "guest.backup", Type: "qemu", ID: 100}, apt, ""},
		{actionRequest{Action: "package.restart", Name: "Plex.Media-Server"}, dsm, "synopkg restart 'Plex.Media-Server'"},
		{actionRequest{Action: "package.uninstall", Name: "x"}, dsm, ""},
	} {
		got, _, err := command(c.r, c.p)
		if got != c.want || (c.want == "") != (err != nil) {
			t.Errorf("%+v: %q %v", c.r, got, err)
		}
	}
	cmd, _ := projectCommand("project.update", Project{Name: "paper", Files: "/srv/it's/compose.yml,/srv/b.yml"})
	base := `docker compose -p 'paper' -f '/srv/it'\''s/compose.yml' -f '/srv/b.yml'`
	if cmd != base+" pull && "+base+" up -d --remove-orphans" {
		t.Error(cmd)
	}
}

func TestParseDetails(t *testing.T) {
	d := parseDocker(`@@version
27.3.1
@@ps
{"ID":"0123456789abcdef","Names":"web-1","Image":"nginx:1.27","State":"running","Status":"Up 3 days (healthy)","Ports":"0.0.0.0:80->80/tcp","Labels":"a=b,com.docker.compose.project=web"}
kaputt
@@projects
[{"Name":"web","Status":"running(1)","ConfigFiles":"/srv/web/compose.yml"}]
@@df
Images|12|3.4GB (40%)
Containers|3|0B
`, Host{Projects: map[string]ProjectOpt{"web": {File: "/srv/web/compose.yml"}, "new": {File: "/srv/new/compose.yaml"}, "x": {Auto: true}}})
	if d.Version != "27.3.1" || len(d.Containers) != 1 || d.Containers[0].Health != "healthy" || d.Containers[0].Project != "web" || d.Containers[0].ID != "0123456789ab" || len(d.Projects) != 2 || d.Projects[0].Name != "new" || d.Projects[1].Status != "running(1)" || d.Images != 12 || d.Reclaim != "3.4GB (40%)" {
		t.Errorf("docker %+v", d)
	}
	p := parseProxmox(`@@node
pve1
@@version
8.2.7
@@guests
[{"id":"qemu/100","type":"qemu","vmid":100,"name":"nas","node":"pve1","status":"running","cpu":0.0512,"maxcpu":4,"mem":4294967296,"maxmem":8589934592,"maxdisk":34359738368,"uptime":86400,"template":0},{"type":"lxc","vmid":101,"name":"dns","node":"pve2","status":"running"}]
@@storage
[{"storage":"local","type":"dir","content":"iso,backup","used":1000,"total":4000,"active":1}]
@@tasks
[{"starttime":1765500000,"endtime":1765500600,"status":"OK","id":"100","user":"root@pam"}]
`)
	if p.Node != "pve1" || len(p.Guests) != 1 || p.Guests[0].MaxMem != 8<<30 || len(p.Storage) != 1 || !p.Storage[0].Backup || len(p.Backups) != 1 || p.Backups[0].Status != "OK" {
		t.Errorf("proxmox %+v", p)
	}
	sn := parseSnapshots(`[{"name":"a","snaptime":100,"description":""},{"name":"b","snaptime":200,"parent":"a"},{"name":"current","parent":"b"}]`)
	if len(sn) != 2 || sn[0].Name != "b" {
		t.Errorf("snapshots %+v", sn)
	}
	s := DSM{Packages: parseDSMPackages("pkg|ContainerManager|Container Manager|24.0.2-1535|1\npkg|Plex||1.2|\n")}
	s.addRoot(`@@updates
[{"beta":false,"id":"ContainerManager","name":"Container Manager","version":"24.0.2-1543"}]
@@dsm
Available update: DSM 7.2.2-72806 Update 2, patch type: smallupdate, restart type: reboot
@@shares
Share Enum Arguments: [0xF0F] ALL
2 Listed:
docker
photo
`)
	if len(s.Packages) != 2 || s.Packages[0].Update != "24.0.2-1543" || s.Packages[1].Name != "Plex" || s.Packages[1].Running || s.Update != "DSM 7.2.2-72806 Update 2" || len(s.Shares) != 2 || s.Shares[0].Name != "docker" || s.Proxy != nil {
		t.Errorf("dsm %+v", s)
	}
	for in, want := range map[string]string{
		"mysqld  Ver 8.0.39-0ubuntu0.24.04.2 for Linux on x86_64": "8.0.39-0ubuntu0.24.04.2", "PHP 8.3.6 (cli) (built: ...)": "8.3.6",
		`openjdk version "21.0.4" 2024-07-16`: "21.0.4", "Docker version 27.3.1, build ce12230": "27.3.1", "go version go1.23.4 linux/amd64": "1.23.4",
		"OpenSSH_9.6p1 Ubuntu-3ubuntu13.5, OpenSSL 3.0.13": "9.6p1", "unknown option": "",
	} {
		if got := versionIn(in); got != want {
			t.Errorf("version in %q: %q", in, got)
		}
	}
	pr := parseProcesses("@@hz\n100\n@@stat1\n10.0 1\n7 (a (b) c) S 1 1 1 0 -1 4 0 0 0 0 100 50 0 0 20 0 1\n@@stat2\n12.0 1\n7 (a (b) c) S 1 1 1 0 -1 4 0 0 0 0 200 150 0 0 20 0 1\n@@ps\n 7 anna 2048 60 /bin/a --x  y\n")
	if pr.Total != 1 || pr.Items[0].CPU != 100 || pr.Items[0].Memory != 2048*1024 || pr.Items[0].Command != "/bin/a --x y" {
		t.Errorf("processes %+v", pr)
	}
}

func TestTile(t *testing.T) {
	p := parseProbe(sampleApt)
	p.Updates, p.Security = 12, 3
	st := Status{Online: true, Checked: time.Now(), Probe: &p}
	f := tileFacts(Host{ID: "nas", Name: "NAS"}, st)
	if f.State != "error" || f.Sub["en"] != "Proxmox VE 8.2.7" || f.Link != "hosts/nas" || len(f.Rows) < 7 {
		t.Fatalf("%+v", f)
	}
	cfg := TileConfig{Fields: []string{"updates", "uptime", "evil", "updates"}}.normalize()
	if strings.Join(cfg.Fields, ",") != "uptime,updates" {
		t.Fatalf("normalize %v", cfg.Fields)
	}
	f = tileFacts(Host{ID: "nas", Name: "NAS", Tile: cfg}, st)
	if len(f.Rows) != 2 || f.Rows[1].Value["de"] != "12, davon 3 Sicherheit" {
		t.Fatalf("rows %+v", f.Rows)
	}
	// Alles abgewählt ist eine Auswahl, keine Vorgabe, auch nach dem Neuladen.
	dir := t.TempDir()
	hs, _ := openHosts(dir)
	hs.add(Host{ID: "a"})
	hs.add(Host{ID: "b", Tile: TileConfig{Hidden: true}})
	hs.setTile("a", TileConfig{Fields: []string{}}, true)
	hs, _ = openHosts(dir)
	b, _ := hs.get("b")
	if len(b.Tile.fields()) != 0 || !b.Tile.Hidden {
		t.Fatalf("after reload %+v", b.Tile)
	}
	if off := tileFacts(Host{ID: "x"}, Status{Checked: time.Now(), LastOnline: time.Now(), Error: "connect_failed"}); off.State != "error" || off.Sub["de"] != "Nicht erreichbar" || len(off.Rows) != 1 {
		t.Fatalf("offline %+v", off)
	}
}
