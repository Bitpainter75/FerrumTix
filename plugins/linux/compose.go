package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Dateien eines Projekts (docker compose) lesen und ändern. Welche Dateien das sind, sagt Docker
// auf dem Gerät, dazu kommt nur die .env daneben; ein Pfad aus dem Browser wählt höchstens eine
// davon aus. Vor dem Speichern prüft docker compose die neue Fassung, und die alte bleibt als Kopie.

// ProjectFile ist eine Datei eines Projekts.
type ProjectFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Etag    string `json:"etag"` // leer: die Datei gibt es noch nicht
	Error   string `json:"error,omitempty"`
}

const (
	maxProjectFile = 256 << 10
	keepCopies     = 5
)

var (
	errConflict   = errors.New("file_changed")
	errTooLarge   = errors.New("file_too_large")
	errNotText    = errors.New("file_not_text")
	errComposeBad = errors.New("compose_invalid")
	errFileAccess = errors.New("file_denied")
)

func etagOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// projectPaths sind die Dateien, die sich ändern lassen.
func projectPaths(p Project) []string {
	var out []string
	for _, f := range strings.Split(p.Files, ",") {
		if f = strings.TrimSpace(f); path.IsAbs(f) && path.Clean(f) == f {
			out = append(out, f)
		}
	}
	if len(out) > 0 {
		if env := path.Join(path.Dir(out[0]), ".env"); !slices.Contains(out, env) {
			out = append(out, env)
		}
	}
	return out
}

func (m *monitor) project(ctx context.Context, s *session, h Host, name string) (Project, error) {
	if !validProject.MatchString(name) {
		return Project{}, errBadAction
	}
	out, err := s.dockerRun(ctx, m.dockerDirect(h), "docker compose ls -a --format json")
	if err != nil {
		return Project{}, err
	}
	if cur, ok := m.hosts.get(h.ID); ok {
		h = cur
	}
	for _, p := range withKnown(parseProjects(out), h) {
		if p.Name == name {
			return p, nil
		}
	}
	return Project{}, errBadAction
}

// fileRun führt einen Befehl an den Dateien aus: mit root, wo das geht (die Dateien gehören oft
// root), sonst als der angemeldete Benutzer.
func (m *monitor) fileRun(ctx context.Context, s *session, h Host, cmd string) (string, error) {
	if canRoot(h, m.get(h.ID)) {
		return s.root(ctx, cmd)
	}
	return capture(ctx, s.c, "sh -c "+shQuote(pathPrefix+cmd), "")
}

func (m *monitor) readFile(ctx context.Context, s *session, h Host, file string) ProjectFile {
	f := ProjectFile{Path: file}
	q := shQuote(file)
	out, err := m.fileRun(ctx, s, h, `if [ ! -e `+q+` ]; then echo none; elif [ ! -f `+q+` ] || [ ! -r `+q+` ]; then echo denied; elif [ "$(wc -c <`+q+`)" -gt 262144 ]; then echo large; else echo ok; cat `+q+`; fi`)
	head, body, _ := strings.Cut(out, "\n")
	switch {
	case err != nil:
		f.Error = errCode(err)
	case head == "ok" && (!utf8.ValidString(body) || strings.ContainsRune(body, 0)):
		f.Error = errNotText.Error()
	case head == "ok":
		f.Content, f.Etag = body, etagOf(body)
	case head == "large":
		f.Error = errTooLarge.Error()
	case head != "none" || path.Base(file) != ".env":
		// Etwa ein Projekt, das in einem Container mit eigenen Pfaden angelegt wurde.
		f.Error = errFileAccess.Error()
	}
	return f
}

// projectFiles liest alle Dateien eines Projekts.
func (m *monitor) projectFiles(ctx context.Context, h Host, name string) ([]ProjectFile, error) {
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	p, err := m.project(ctx, s, h, name)
	if err != nil {
		return nil, err
	}
	out := []ProjectFile{}
	for _, f := range projectPaths(p) {
		out = append(out, m.readFile(ctx, s, h, f))
	}
	return out, nil
}

// saveResult ist das Ergebnis des Speicherns; Output erklärt, was docker compose beanstandet.
type saveResult struct {
	File   ProjectFile `json:"file"`
	Copy   string      `json:"copy,omitempty"`
	Error  string      `json:"error,omitempty"`
	Output string      `json:"output,omitempty"`
}

// saveProjectFile prüft und speichert eine Datei. etag ist der Stand, den der Browser gelesen hat.
func (m *monitor) saveProjectFile(ctx context.Context, h Host, name, file, content, etag string) (saveResult, error) {
	if len(content) > maxProjectFile {
		return saveResult{}, errTooLarge
	}
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return saveResult{}, errNotText
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return saveResult{}, err
	}
	defer s.Close()
	p, err := m.project(ctx, s, h, name)
	if err != nil {
		return saveResult{}, err
	}
	paths := projectPaths(p)
	if !slices.Contains(paths, file) {
		return saveResult{}, errBadAction
	}
	cur := m.readFile(ctx, s, h, file)
	if cur.Error != "" {
		return saveResult{}, errFileAccess
	}
	if cur.Etag != etag {
		return saveResult{}, errConflict
	}
	stamp := m.now().Format("20060102_150405")
	script := saveScript(p, paths, file, stamp, cur.Etag != "")
	// Der Inhalt kommt über stdin, nie in die Befehlszeile: dort könnten ihn andere Benutzer des
	// Geräts in der Prozessliste lesen.
	root := canRoot(h, m.get(h.ID))
	line, stdin := "sh -c "+shQuote(pathPrefix+script), ""
	if root {
		line, stdin = sudoWrap(h, s.pw, pathPrefix+script)
	}
	out := &limitedBuffer{max: 64 << 10}
	errOut := &limitedBuffer{max: 64 << 10}
	err = runSplit(ctx, s.c, line, stdin+stdinMark+"\n"+content, out, errOut)
	if err != nil && sudoRefused(errOut.String()) {
		return saveResult{}, errNoSudo
	}
	last := ""
	if l := lines(out.String()); len(l) > 0 {
		last = strings.TrimSpace(l[len(l)-1])
	}
	switch {
	case last == "invalid":
		return saveResult{File: cur, Error: errComposeBad.Error(), Output: strings.TrimSpace(errOut.String())}, nil
	case err != nil || last != "saved":
		return saveResult{}, errFileAccess
	}
	res := saveResult{File: m.readFile(ctx, s, h, file)}
	if cur.Etag != "" {
		res.Copy = file + ".fnx-" + stamp
	}
	return res, nil
}

// stdinMark trennt in stdin das Kennwort für sudo vom Inhalt der Datei.
const stdinMark = "@@ferrumtix-content"

// saveScript: neue Fassung aus stdin neben die Datei legen, mit docker compose prüfen, alte Fassung
// kopieren, Inhalt übernehmen (cat statt mv, damit Besitzer und Rechte bleiben), alte Kopien
// aufräumen. Die .env lässt sich nur im Zusammenspiel prüfen: --env-file nimmt die neue.
func saveScript(p Project, paths []string, file, stamp string, exists bool) string {
	tmp := path.Join(path.Dir(file), ".fnx-"+stamp+".tmp")
	base := "docker compose -p " + shQuote(p.Name) + " --project-directory " + shQuote(path.Dir(paths[0]))
	isEnv := !slices.Contains(strings.Split(strings.ReplaceAll(p.Files, " ", ""), ","), file) && path.Base(file) == ".env"
	if isEnv {
		base += " --env-file " + shQuote(tmp)
	}
	for _, f := range strings.Split(p.Files, ",") {
		if f = strings.TrimSpace(f); f == file {
			f = tmp
		}
		base += " -f " + shQuote(f)
	}
	q, t := shQuote(file), shQuote(tmp)
	// Vor der Marke kann das Kennwort für sudo stehen: braucht sudo es nicht (Regel ohne Kennwort),
	// bleibt es in stdin liegen und darf nie in die Datei geraten.
	s := "umask 077; while IFS= read -r l; do [ \"$l\" = " + stdinMark + " ] && break; done; cat >" + t + " || exit 1\ntrap 'rm -f " + strings.ReplaceAll(t, "'", `'\''`) + "' EXIT\n" +
		"if ! " + base + " config -q; then echo invalid; exit 1; fi\n"
	if exists {
		s += "cp -p " + q + " " + shQuote(file+".fnx-"+stamp) + " || exit 1\n"
	} else {
		// Eine neue .env gehört, wem die compose-Datei gehört.
		ref := shQuote(paths[0])
		s += ": >" + q + " || exit 1\nchown --reference=" + ref + " " + q + " 2>/dev/null; chmod --reference=" + ref + " " + q + " 2>/dev/null\n"
	}
	s += "cat " + t + " >" + q + " || exit 1\n"
	// Die Namen tragen die Zeit, ls sortiert sie also nach Alter.
	s += "ls -1r " + q + ".fnx-????????_?????? 2>/dev/null | tail -n +" + strconv.Itoa(keepCopies+1) + " | while IFS= read -r f; do rm -f \"$f\"; done\necho saved"
	return s
}
