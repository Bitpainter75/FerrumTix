package main

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestValidUnit(t *testing.T) {
	for _, u := range []string{"ssh.service", "user@1000.service", "dev-disk-by\\x2did.swap", "pkg-ContainerManager-dockerd.service", "backup.timer"} {
		if !validUnit.MatchString(u) {
			t.Errorf("rejected %q", u)
		}
	}
	for _, u := range []string{"", "ssh", "-H.service", "a b.service", "a;reboot.service", "../x.service", "a'.service", "x.service\n"} {
		if validUnit.MatchString(u) {
			t.Errorf("accepted %q", u)
		}
	}
}

// Auf diesem Rechner, wenn er systemd hat: Status und Protokoll stehen getrennt, auch bei einem
// Dienst, den es nicht gibt.
func TestUnitInfoReal(t *testing.T) {
	if exec.Command("systemctl", "is-system-running").Run() != nil && exec.Command("journalctl", "-n", "1").Run() != nil {
		t.Skip("no systemd")
	}
	mon, h, _ := realHost(t, t.TempDir())
	u, err := mon.unitInfo(context.Background(), h, "systemd-journald.service")
	if err != nil || !strings.Contains(u.Status, "Active:") || strings.Contains(u.Status, "@@") || u.Log == "" {
		t.Fatalf("%v %+v", err, u)
	}
	if u, err = mon.unitInfo(context.Background(), h, "gibt-es-nicht.service"); err != nil || !strings.Contains(u.Status, "could not be found") {
		t.Fatalf("%v %+v", err, u)
	}
	if _, err := mon.unitInfo(context.Background(), h, "x;id.service"); err != errBadAction {
		t.Fatal(err)
	}
}
