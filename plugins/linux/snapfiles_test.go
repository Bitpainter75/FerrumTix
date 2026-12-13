package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestorePlan(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"a.txt", " [a.txt]"},
		{"x/y/a.txt", "x/y [a.txt]"},
		{"x/y/a.txt x/y/b", "x/y [a.txt b]"},
		{"x/y/a.txt x/z/a.txt", "x [y/a.txt z/a.txt]"},
		{"x x/y/a.txt x/y", " [x]"},
		{"x/y xy/z", " [x/y xy/z]"},
		{"x/y/z x/y", "x [y]"},
	} {
		base, rest := restorePlan(strings.Fields(c.in))
		if got := fmt.Sprintf("%s %v", base, rest); got != c.want {
			t.Errorf("%s: %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValidRestore(t *testing.T) {
	ok := actionRequest{Name: "photo", Text: "GMT+01-2026.12.12-03.00.02", Folder: "Wiederhergestellt 2026-12-12", Paths: []string{"a/b"}}
	if !validRestore(ok) {
		t.Fatal("rejected")
	}
	for _, f := range []func(*actionRequest){
		func(r *actionRequest) { r.Name = "../x" }, func(r *actionRequest) { r.Text = "x" }, func(r *actionRequest) { r.Folder = "" },
		func(r *actionRequest) { r.Folder = "a/b" }, func(r *actionRequest) { r.Folder = ".." }, func(r *actionRequest) { r.Folder = "@eaDir" },
		func(r *actionRequest) { r.Paths = nil }, func(r *actionRequest) { r.Paths = []string{""} }, func(r *actionRequest) { r.Paths = []string{"../x"} },
		func(r *actionRequest) { r.Paths = []string{"/etc"} }, func(r *actionRequest) { r.Paths = []string{"a//b"} }, func(r *actionRequest) { r.Paths = []string{"a\nb"} },
	} {
		r := ok
		if f(&r); validRestore(r) {
			t.Errorf("accepted %+v", r)
		}
	}
}

// Ein nachgebautes Volume: Auflisten und Wiederherstellen mit den echten Befehlen.
func TestSnapFilesReal(t *testing.T) {
	root, err := os.MkdirTemp("/var/tmp", "ftxsnap") // oft BTRFS, anders als /tmp
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	old := volumeGlob
	volumeGlob = root + "/volume[0-9]*"
	t.Cleanup(func() { volumeGlob = old })
	const share, snap = "Müllers Fotos", "GMT+01-2026.12.12-03.00.02"
	d := filepath.Join(root, "volume1", "@sharesnap", share, snap)
	write := func(p, s string) {
		p = filepath.Join(d, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write("2024/Ostern/it's $HOME.jpg", "bild")
	write("2024/Ostern/b.jpg", "b")
	write("2025/b.jpg", "anderes b")
	write(".versteckt", "x")
	write("-rf", "strich")
	write("zeile\numbruch", "x")
	write("@eaDir/thumb", "x")
	os.Symlink("/etc", filepath.Join(d, "hinaus"))
	shareDir := filepath.Join(root, "volume1", share)
	os.MkdirAll(filepath.Join(shareDir, "Zurück"), 0o755) // belegt: es wird "Zurück (2)"
	os.WriteFile(filepath.Join(shareDir, "Zurück", "bleibt"), []byte("alt"), 0o644)

	mon, h, core := realHost(t, t.TempDir())
	mon.status[h.ID] = Status{Online: true, Probe: &Probe{DSM: "7.2.2"}}
	ctx := context.Background()
	names := func(dir string) string {
		l, err := mon.snapFiles(ctx, h, share, snap, dir)
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, e := range l.Entries {
			n := e.Name
			if e.Dir {
				n += "/"
			}
			if e.Link {
				n += "@"
			}
			out = append(out, n)
		}
		return strings.Join(out, " ")
	}
	if got := names(""); got != "2024/ 2025/ -rf .versteckt hinaus@" {
		t.Errorf("root: %q", got)
	}
	if got := names("2024/Ostern"); got != "b.jpg it's $HOME.jpg" {
		t.Errorf("folder: %q", got)
	}
	if got := names("hinaus"); got != "snapshot_gone" {
		t.Errorf("symlink followed: %q", got)
	}
	if got := names("gibt/es/nicht"); got != "snapshot_gone" {
		t.Errorf("missing: %q", got)
	}

	restore := func(paths ...string) *actionRun {
		mon.mu.Lock()
		mon.status[h.ID] = Status{Online: true, Probe: &Probe{DSM: "7.2.2"}}
		mon.mu.Unlock()
		return mon.runNow(t, h, actionRequest{Action: "share.restore", Name: share, Text: snap, Folder: "Zurück", Paths: paths})
	}
	r := restore("2024/Ostern/it's $HOME.jpg", "2025", "-rf", "hinaus")
	if !r.OK {
		t.Fatalf("%s %s", r.Error, r.output())
	}
	t.Log(r.output())
	got := func(p string) string {
		b, err := os.ReadFile(filepath.Join(shareDir, p))
		if err != nil {
			return err.Error()
		}
		return string(b)
	}
	if got("Zurück (2)/2024/Ostern/it's $HOME.jpg") != "bild" || got("Zurück (2)/2025/b.jpg") != "anderes b" || got("Zurück (2)/-rf") != "strich" || got("Zurück/bleibt") != "alt" {
		t.Error("restored files wrong")
	}
	if l, err := os.Readlink(filepath.Join(shareDir, "Zurück (2)", "hinaus")); err != nil || l != "/etc" {
		t.Error("symlink was followed", err)
	}
	if _, err := os.Stat(filepath.Join(shareDir, "Zurück (2)", "2024", "Ostern", "b.jpg")); err == nil {
		t.Error("restored more than chosen")
	}
	if _, err := os.Stat(filepath.Join(shareDir, "Zurück (2)", ".ferrumtix-probe")); err == nil {
		t.Error("probe left behind")
	}
	if r := restore("2024/Ostern"); !r.OK || got("Zurück (3)/Ostern/b.jpg") != "b" {
		t.Errorf("folder: %s", r.output())
	}

	// Herunterladen: über die echten Wege des Plugins.
	os.MkdirAll(filepath.Join(d, "2024/leer"), 0o755)
	write("2024/groß.txt", strings.Repeat("text ", 1<<20))
	os.Link(filepath.Join(d, "2024/Ostern/b.jpg"), filepath.Join(d, "2024/b-noch-einmal.jpg"))
	os.Symlink("/etc/passwd", filepath.Join(d, "2024/passwd"))
	srv := httptest.NewServer((&api{hosts: mon.hosts, mon: mon, core: &auditCore{fakeCore: core}}).Handler())
	defer srv.Close()
	load := func(paths ...string) (string, string, []byte, error) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"snapshot": snap, "paths": paths})
		res, err := http.Post(srv.URL+"/api/hosts/"+h.ID+"/shares/"+url.PathEscape(share)+"/download", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var out struct{ Token, Name, Error string }
		json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if out.Token == "" {
			return "", out.Error, nil, nil
		}
		if res, err = http.Get(srv.URL + "/api/downloads/" + out.Token); err != nil {
			return out.Name, "", nil, err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if _, p, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition")); p["filename"] != out.Name {
			t.Errorf("file name %q, want %q", p["filename"], out.Name)
		}
		return out.Name, res.Header.Get("Content-Type"), b, err
	}
	unzip := func(b []byte) map[string]string {
		t.Helper()
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, f := range z.File {
			r, _ := f.Open()
			c, err := io.ReadAll(r)
			if err != nil {
				t.Error(f.Name, err)
			}
			m[f.Name] = string(c)
		}
		return m
	}
	if n, ct, b, err := load("2024/Ostern/it's $HOME.jpg"); err != nil || n != "it's $HOME.jpg" || ct != "application/octet-stream" || string(b) != "bild" {
		t.Errorf("single file: %q %q %q %v", n, ct, b, err)
	}
	n, ct, b, err := load("2024")
	if err != nil || n != "2024.zip" || ct != "application/zip" {
		t.Fatalf("folder: %q %q %v", n, ct, err)
	}
	m := unzip(b)
	if len(m) != 7 || m["2024/Ostern/b.jpg"] != "b" || m["2024/b-noch-einmal.jpg"] != "b" || len(m["2024/groß.txt"]) != 5<<20 || len(b) > 1<<20 {
		for k := range m {
			t.Log(k)
		}
		t.Errorf("folder: %d entries, %d bytes", len(m), len(b))
	}
	if n, _, b, err := load("2025/b.jpg", "2024/Ostern", "-rf", "hinaus"); err != nil || n != share+" 2026-12-12 03-00-02.zip" {
		t.Errorf("several: %q %v", n, err)
	} else if m := unzip(b); len(m) != 5 || m["2025/b.jpg"] != "anderes b" || m["-rf"] != "strich" {
		t.Errorf("several: %v", m)
	}
	for paths, want := range map[string]string{"hinaus": "only_links", "hinaus/passwd": "snapshot_gone", "gibt/es/nicht": "snapshot_gone", "../x": "bad_action"} {
		if _, got, _, _ := load(paths); got != want {
			t.Errorf("%s: %q, want %q", paths, got, want)
		}
	}
	// Ein Lesefehler mittendrin bricht die Verbindung ab, statt ein halbes Archiv zu liefern.
	os.Chmod(filepath.Join(d, "2024/groß.txt"), 0)
	if os.Geteuid() != 0 {
		if _, _, _, err := load("2024"); err == nil {
			t.Error("incomplete archive looks complete")
		}
	}
	os.Chmod(filepath.Join(d, "2024/groß.txt"), 0o640)
	// Der Schlüssel gilt nur für das Konto, das ihn bekam.
	tok, _, err := mon.prepareDownload(ctx, h, share, snap, []string{"2024"}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mon.downloads.get(tok, 8); ok {
		t.Error("token works for another account")
	}

	// Die größte erlaubte Auswahl: jede Datei in einem eigenen Ordner, lange Namen.
	var many []string
	for i := range maxSnapPaths {
		p := fmt.Sprintf("viele/ordner-%03d/%s.txt", i, strings.Repeat("n", 140))
		write(p, "x")
		many = append(many, p)
	}
	if !validRestore(actionRequest{Name: share, Text: snap, Folder: "Zurück", Paths: many}) {
		t.Fatal("large selection rejected")
	}
	if r := restore(many...); !r.OK || !strings.Contains(r.output(), "500 files restored") {
		t.Errorf("large selection: %q %.300s", r.Error, r.output())
	}
	if _, _, b, err := load(many...); err != nil || len(unzip(b)) != maxSnapPaths {
		t.Errorf("large download: %v", err)
	}
	if r := restore("hinaus/passwd"); r.OK || r.Error != "snapshot_gone" {
		t.Errorf("through a symlink: %q %s", r.Error, r.output())
	}
	if _, err := os.Stat(filepath.Join(shareDir, "Zurück (5)")); err == nil {
		t.Error("empty folder left behind")
	}
}
