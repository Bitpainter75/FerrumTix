package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testDigest = "0123456789abcdef0123456789abcdef01234567"

func ptr[T any](v T) *T { return &v }

func TestGuestConfig(t *testing.T) {
	c, err := parseGuestConfig("qemu", `@@config
{"name":"web","cores":2,"sockets":2,"memory":"4096","balloon":2048,"onboot":1,"startup":"order=3,up=30","vcpus":4,"description":"a\nb","digest":"`+testDigest+`"}
@@pending
[{"key":"cores","value":1,"pending":2},{"key":"name","value":"web"},{"key":"cpulimit","value":1,"delete":1}]
`)
	if err != nil || c.Name != "web" || c.Cores != 2 || c.Sockets != 2 || c.Memory != 4096 || !c.Onboot || c.Order != 3 || strings.Join(c.Pending, " ") != "cores cpulimit" {
		t.Fatalf("%+v %v", c, err)
	}
	c.MaxCores, c.MaxMemory = 8, 16384
	for _, x := range []struct {
		s    GuestSet
		want string
		err  error
	}{
		{GuestSet{Cores: ptr(2), Memory: ptr(4096), Onboot: ptr(true), Order: ptr(3), Name: ptr("web")}, "", nil},
		{GuestSet{Cores: ptr(4)}, "qm set 100 --cores '4'", nil},
		{GuestSet{Cores: ptr(1)}, "qm set 100 --cores '1' --vcpus '2'", nil},
		{GuestSet{Cores: ptr(5)}, "", errTooMuch},
		{GuestSet{Cores: ptr(0)}, "", errBadAction},
		{GuestSet{Memory: ptr(1024)}, "qm set 100 --memory '1024' --balloon '1024'", nil},
		{GuestSet{Memory: ptr(32768)}, "", errTooMuch},
		{GuestSet{Onboot: ptr(false), Order: ptr(-1)}, "qm set 100 --onboot '0' --startup 'up=30'", nil},
		{GuestSet{Name: ptr("web2")}, "qm set 100 --name 'web2'", nil},
		{GuestSet{Swap: ptr(1)}, "", nil},
	} {
		x.s.Digest = testDigest
		if x.want != "" {
			x.want += " --digest " + testDigest
		}
		if got, err := c.setCommand("qemu", 100, &x.s); got != x.want || err != x.err {
			t.Errorf("%s: %q %v", x.s.changes(), got, err)
		}
	}
	if _, err := c.setCommand("qemu", 100, &GuestSet{Digest: strings.Repeat("a", 40)}); err != errGuestChanged {
		t.Error(err)
	}
	l, err := parseGuestConfig("lxc", "@@config\n{\"hostname\":\"dns\",\"memory\":\"current=1024\",\"startup\":\"2\",\"digest\":\""+testDigest+"\"}\n@@pending\nkaputt\n")
	if err != nil || l.Name != "dns" || l.Cores != 0 || l.Memory != 1024 || l.Swap != 512 || l.Order != 2 {
		t.Fatalf("%+v %v", l, err)
	}
	if got, _ := l.setCommand("lxc", 101, &GuestSet{Cores: ptr(2), Swap: ptr(0), Order: ptr(-1), Name: ptr("dns2"), Digest: testDigest}); got != "pct set 101 --cores '2' --swap '0' --hostname 'dns2' --delete 'startup' --digest "+testDigest {
		t.Error(got)
	}
	if _, err := parseGuestConfig("lxc", "@@config\n\n"); err == nil {
		t.Error("empty configuration accepted")
	}
	for _, s := range []*GuestSet{nil, {}, {Digest: testDigest, Name: ptr("a b")}, {Digest: testDigest, Name: ptr("-x")}, {Digest: testDigest, Memory: ptr(0)}, {Digest: "x; reboot"}} {
		if s.valid() {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestClone(t *testing.T) {
	for _, x := range []struct {
		typ  string
		c    *GuestClone
		want string
	}{
		{"qemu", &GuestClone{ID: 111, Name: "web2", Storage: "local-zfs"}, "qm clone 100 111 --name 'web2' --full 1 --storage 'local-zfs' && qm set 111 --onboot 0"},
		{"lxc", &GuestClone{ID: 111, Name: "web2", Linked: true}, "pct clone 100 111 --hostname 'web2' --full 0 && pct set 111 --onboot 0"},
		{"qemu", &GuestClone{ID: 111, Name: "web2", Linked: true, Storage: "local"}, ""},
		{"qemu", &GuestClone{ID: 100, Name: "web2"}, ""},
		{"qemu", &GuestClone{ID: 111, Name: "$(reboot)"}, ""},
		{"qemu", &GuestClone{ID: 111}, ""},
		{"qemu", nil, ""},
	} {
		if got, _ := guestCommand(actionRequest{Action: "guest.clone", Type: x.typ, ID: 100, Clone: x.c}); got != x.want {
			t.Errorf("%+v: %q", x.c, got)
		}
	}
}

// Der Klon eines laufenden Containers geht über einen Snapshot, der auch nach einem Fehler wieder
// verschwindet.
func TestCloneRunningContainer(t *testing.T) {
	cmd, ok := guestCommand(actionRequest{Action: "guest.clone", Type: "lxc", ID: 101, Clone: &GuestClone{ID: 111, Name: "dns2"}})
	if !ok {
		t.Fatal("rejected")
	}
	for _, x := range []struct {
		state, fail, want string
		ok                bool
	}{
		{"running", "", "snapshot clone delsnapshot set", true},
		{"running", "clone", "snapshot clone delsnapshot", false},
		{"running", "snapshot", "snapshot", false},
		{"stopped", "", "clone set", true},
		{"stopped", "clone", "clone", false},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "pct"), []byte("#!/bin/sh\n[ $1 = status ] && { echo status: "+x.state+"; exit; }\necho \"$@\" >>"+dir+"/log\n[ \"$1\" != \""+x.fail+"\" ]\n"), 0o755)
		c := exec.Command("sh", "-c", detached(cmd))
		c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
		out, err := c.CombinedOutput()
		log, _ := os.ReadFile(filepath.Join(dir, "log"))
		var verbs []string
		snap := ""
		for _, l := range lines(string(log)) {
			f := strings.Fields(l)
			verbs = append(verbs, f[0])
			switch f[0] {
			case "snapshot":
				snap = f[2]
			case "clone":
				if snap != "" && f[len(f)-1] != snap {
					t.Error("not cloned from the snapshot:", l)
				}
			case "delsnapshot":
				if f[2] != snap || !validSnapshot.MatchString(snap) {
					t.Error("wrong snapshot removed:", l)
				}
			}
		}
		if strings.Join(verbs, " ") != x.want || (err == nil) != x.ok {
			t.Errorf("%+v: %v %v %s", x, verbs, err, out)
		}
	}
}
