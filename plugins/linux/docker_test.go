package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRef(t *testing.T) {
	for in, want := range map[string]string{
		"nginx": "registry-1.docker.io library/nginx latest", "nginx:1.27": "registry-1.docker.io library/nginx 1.27",
		"linuxserver/plex": "registry-1.docker.io linuxserver/plex latest", "docker.io/library/redis:7": "registry-1.docker.io library/redis 7",
		"ghcr.io/a/b/c:v1.2": "ghcr.io a/b/c v1.2", "localhost:5000/x": "localhost:5000 x latest", "registry.lan:5000/a/b:1": "registry.lan:5000 a/b 1",
		"nginx@sha256:abc": "", "sha256:abcdef": "", "ghcr.io/a/../b": "", "a b": "", "": "",
	} {
		r, ok := parseRef(in)
		got := ""
		if ok {
			got = r.registry + " " + r.repo + " " + r.tag
		}
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

const sampleImages = `@@containers
/web|nginx:1.27|sha256:aaa
/web2|nginx:1.27|sha256:aaa
/db|REG/team/db:1|sha256:bbb
/own|my-app|sha256:ccc
/priv|REG/secret/x:1|sha256:ddd
@@images
sha256:aaa|["nginx@sha256:old"]
sha256:bbb|["REG/team/db@sha256:same"]
sha256:ccc|[]
sha256:ddd|["REG/secret/x@sha256:1"]
`

func TestCompareImages(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprintf(w, `{"token":"%s"}`, r.URL.Query().Get("scope"))
			return
		}
		if r.Method != http.MethodHead {
			t.Error("method", r.Method)
		}
		repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/"), "/manifests/1")
		if r.Header.Get("Authorization") != "Bearer repository:"+repo+":pull" || repo == "secret/x" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="reg"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Docker-Content-Digest", map[string]string{"team/db": "sha256:same", "team/new": "sha256:2"}[repo])
	}))
	defer srv.Close()
	reg := strings.TrimPrefix(srv.URL, "http://")
	c := &registryClient{http: srv.Client(), scheme: "http"}
	items := parseImages(strings.ReplaceAll(strings.Replace(sampleImages, "nginx", "REG/team/new", -1), "REG", reg))
	items = append([]Image{}, items...)
	for i := range items {
		items[i].Ref = strings.Replace(items[i].Ref, "new:1.27", "new:1", 1)
	}
	c.compare(context.Background(), items)
	got := map[string]string{}
	for _, x := range items {
		got[strings.Join(x.Containers, ",")] = x.State + x.Error
	}
	if got["web,web2"] != "new" || got["db"] != "current" || got["own"] != "local" || got["priv"] != "unknownregistry_auth" {
		t.Fatalf("%+v", got)
	}
	if o := (&ImageState{Items: items}).outdated(); strings.Join(o, ",") != "web,web2" {
		t.Fatal(o)
	}
}

// TestRealRegistry fragt echte Registrys, nur mit FTX_REAL_REGISTRY=1.
func TestRealRegistry(t *testing.T) {
	if os.Getenv("FTX_REAL_REGISTRY") == "" {
		t.Skip()
	}
	c := newRegistryClient()
	for _, s := range []string{"nginx:1.27", "ghcr.io/bitpainter75/ferrumnix:latest", "lscr.io/linuxserver/plex:latest", "quay.io/prometheus/prometheus:latest", "mcr.microsoft.com/dotnet/runtime:8.0"} {
		r, _ := parseRef(s)
		d, err := c.digest(context.Background(), r)
		t.Log(s, d, err)
		if err != nil {
			t.Error(s, err)
		}
	}
}

// Das Skript zum Speichern, mit einem Ersatz für docker, der Dateien mit "bad" ablehnt.
func TestSaveScript(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "it's here")
	bin := t.TempDir()
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho \"$@\" >>"+filepath.Join(bin, "calls")+"\nf=; for a in \"$@\"; do [ \"$f\" = 1 ] && { grep -q bad \"$a\" && { echo 'yaml: line 1' >&2; exit 15; }; }; f=; case $a in -f|--env-file) f=1;; esac; done; exit 0\n"), 0o755)
	file := filepath.Join(dir, "compose.yml")
	os.WriteFile(file, []byte("old\n"), 0o640)
	for i := range 7 {
		os.WriteFile(fmt.Sprintf("%s.fnx-2026010%d_000000", file, i+1), nil, 0o600)
	}
	p := Project{Name: "web", Files: file}
	paths := projectPaths(p)
	if len(paths) != 2 || paths[1] != filepath.Join(dir, ".env") {
		t.Fatal(paths)
	}
	save := func(target, stamp, stdin string, exists bool) string {
		c := exec.Command("sh", "-c", saveScript(p, paths, target, stamp, exists))
		c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		c.Stdin = strings.NewReader(stdin)
		out, _ := c.Output()
		return strings.TrimSpace(string(out))
	}
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	if got := save(file, "20261212_100000", stdinMark+"\nbad\n", true); got != "invalid" || read(file) != "old\n" {
		t.Fatal(got, read(file))
	}
	// Ein Kennwort, das sudo nicht abgeholt hat, landet nicht in der Datei.
	if got := save(file, "20261212_100001", "geheim\n"+stdinMark+"\nnew: '1'\n", true); got != "saved" || read(file) != "new: '1'\n" || read(file+".fnx-20261212_100001") != "old\n" {
		t.Fatal(got, read(file))
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o640 {
		t.Fatal(st.Mode())
	}
	if l, _ := filepath.Glob(strings.ReplaceAll(file, "'", "?") + ".fnx-*"); len(l) != keepCopies {
		t.Fatal(l)
	}
	if l, _ := filepath.Glob(filepath.Join(strings.ReplaceAll(dir, "'", "?"), ".fnx-*")); len(l) != 0 {
		t.Fatal("left over", l)
	}
	if got := save(paths[1], "20261212_100002", stdinMark+"\nA=1\n", false); got != "saved" || read(paths[1]) != "A=1\n" || !strings.Contains(read(filepath.Join(bin, "calls")), "--env-file") {
		t.Fatal(got)
	}
}
