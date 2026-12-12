package main

import (
	"context"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Dateien aus Snapshots einer DSM-Freigabe: ansehen und in einen neuen Ordner der Freigabe
// zurückholen. DSM hält jeden Snapshot als Ordner unter <volume>/@sharesnap/<freigabe>/<zeit>, nur
// lesbar. Nichts wird überschrieben: das Ziel ist immer ein Ordner, den es noch nicht gab.

// volumeGlob sind die Orte der Volumes (im Test ein eigener Ordner).
var volumeGlob = "/volume[0-9]*"

var (
	errSnapGone = errors.New("snapshot_gone")
	errNoSpace  = errors.New("not_enough_space")
)

const (
	maxSnapEntries = 5000
	maxSnapPaths   = 500
)

// SnapEntry ist ein Eintrag in einem Ordner eines Snapshots.
type SnapEntry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir,omitempty"`
	Link  bool   `json:"link,omitempty"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
}

// SnapListing ist ein Ordner eines Snapshots.
type SnapListing struct {
	Entries   []SnapEntry `json:"entries"`
	Truncated bool        `json:"truncated,omitempty"`
}

// validSnapPath: relativ zum Snapshot, "" ist seine Wurzel.
func validSnapPath(p string) bool {
	return p == "" || len(p) <= 4000 && utf8.ValidString(p) && !path.IsAbs(p) && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../") &&
		!strings.ContainsFunc(p, func(r rune) bool { return r < ' ' || r == 127 })
}

// snapEnter setzt D auf den Snapshot und S auf die Freigabe daneben. enter <pfad> wechselt in einen
// Ordner des Snapshots und prüft, dass kein Symlink hinausführt: gelesen wird als root.
func snapEnter(share, snap string) string {
	return `share=` + shQuote(share) + `; D=; for v in ` + volumeGlob + `; do
  if [ -d "$v/@sharesnap/$share/"` + shQuote(snap) + ` ] && [ -d "$v/$share" ] && [ ! -L "$v/$share" ]; then D=$(cd -P "$v/@sharesnap/$share/"` + shQuote(snap) + ` && pwd -P); S="$v/$share"; break; fi; done
[ -n "$D" ] || { echo "@@gone"; exit 3; }
enter() { cd -P "$D/$1" 2>/dev/null && [ "$(pwd -P)" = "$D${1:+/$1}" ] || { echo "@@gone"; exit 3; }; }
`
}

// snapListCommand: ein Name endet mit "/", so fallen Namen mit Zeilenumbruch auf und weg.
func snapListCommand(share, snap, dir string) string {
	return snapEnter(share, snap) + "enter " + shQuote(dir) + `
echo "@@ok"
for f in * .[!.]* ..?*; do if [ -e "$f" ] || [ -L "$f" ]; then printf './%s\0' "$f"; fi; done | xargs -0 stat -c '/%f|%s|%Y|%n/' 2>/dev/null | head -n ` + strconv.Itoa(maxSnapEntries+1) + `
true`
}

func parseSnapList(out string) (SnapListing, error) {
	head, body, _ := strings.Cut(out, "\n")
	if strings.TrimSpace(head) != "@@ok" {
		return SnapListing{}, errSnapGone
	}
	res := SnapListing{Entries: []SnapEntry{}}
	all := lines(body)
	if len(all) > maxSnapEntries {
		all, res.Truncated = all[:maxSnapEntries], true
	}
	for _, l := range all {
		f := strings.SplitN(l, "|", 4)
		if len(f) != 4 || !strings.HasPrefix(f[0], "/") || !strings.HasSuffix(f[3], "/") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(f[3], "./"), "/")
		mode, err := strconv.ParseUint(f[0][1:], 16, 32)
		if err != nil || name == "" || strings.Contains(name, "/") || !validSnapPath(name) || name == "@eaDir" {
			continue
		}
		kind := mode & 0xf000
		if kind != 0x4000 && kind != 0x8000 && kind != 0xa000 {
			continue // Geräte, Sockets
		}
		e := SnapEntry{Name: name, Dir: kind == 0x4000, Link: kind == 0xa000, Size: toInt(f[1]), MTime: toInt(f[2])}
		if e.Dir {
			e.Size = 0
		}
		res.Entries = append(res.Entries, e)
	}
	slices.SortFunc(res.Entries, func(a, b SnapEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return res, nil
}

func (m *monitor) snapFiles(ctx context.Context, h Host, share, snap, dir string) (SnapListing, error) {
	if !validShare(share) || !validSnapTime.MatchString(snap) || !validSnapPath(dir) {
		return SnapListing{}, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return SnapListing{}, err
	}
	defer s.Close()
	out, err := s.root(ctx, snapListCommand(share, snap, dir))
	if err != nil {
		return SnapListing{}, err
	}
	return parseSnapList(out)
}

// validRestore prüft die Auswahl einer Wiederherstellung.
func validRestore(req actionRequest) bool {
	if !validShare(req.Name) || !validSnapTime.MatchString(req.Text) || !validShare(req.Folder) || strings.HasPrefix(req.Folder, ".") || strings.HasPrefix(req.Folder, "@") || strings.HasPrefix(req.Folder, "#") ||
		len(req.Paths) == 0 || len(req.Paths) > maxSnapPaths {
		return false
	}
	for _, p := range req.Paths {
		if p == "" || !validSnapPath(p) {
			return false
		}
	}
	// Das ganze Kommando ist ein einzelnes Argument (höchstens 128 KB); die Auswahl steht einmal
	// darin, zweimal weiter verpackt. Dieselbe Grenze rechnet ui/plugin.js aus.
	return len(shQuote(shQuote(pathArgs(req.Paths)))) < 100<<10
}

// restorePlan lässt weg, was ein gewählter Ordner schon enthält, und nennt den gemeinsamen Ordner
// der Auswahl: ab dort bleibt der Aufbau im Ziel erhalten, so stoßen gleiche Namen nie zusammen.
func restorePlan(paths []string) (base string, rest []string) {
	for _, p := range slices.Compact(slices.Sorted(slices.Values(paths))) {
		if !slices.ContainsFunc(rest, func(q string) bool { return strings.HasPrefix(p, q+"/") }) {
			rest = append(rest, p)
		}
	}
	base = path.Dir(rest[0])
	for _, p := range rest {
		for base != "." && !strings.HasPrefix(p, base+"/") {
			base = path.Dir(base)
		}
	}
	if base == "." {
		return "", rest
	}
	for i := range rest {
		rest[i] = strings.TrimPrefix(rest[i], base+"/")
	}
	return base, rest
}

func pathArgs(paths []string) string {
	q := make([]string, len(paths))
	for i, p := range paths {
		q[i] = shQuote("./" + p)
	}
	return strings.Join(q, " ")
}

// restoreCommand kopiert die Auswahl. Auf demselben Volume teilt sich die Kopie die Daten mit dem
// Snapshot (reflink), kostet also kaum Zeit und Platz; geht das nicht, prüft es vorher den Platz.
// Danach gelten im neuen Ordner die Rechte der Freigabe (synoacltool), denn die Rechte der
// ursprünglichen Ordner darüber kommen nicht mit.
func restoreCommand(share, snap, folder string, paths []string) string {
	base, rest := restorePlan(paths)
	s := snapEnter(share, snap) + "b=" + shQuote(base) + "\nset -- " + pathArgs(rest) + `
for p; do p=${p#./}; case "$p" in */*) enter "${b:+$b/}${p%/*}";; *) enter "$b";; esac; done
enter "$b"
name=` + shQuote(folder) + `; t="$S/$name"; n=1
while ! mkdir "$t" 2>/dev/null; do [ -e "$t" ] || { echo "cannot create $t"; exit 1; }; n=$((n+1)); [ "$n" -le 99 ] || exit 1; t="$S/$name ($n)"; done
f=$(find "$@" -type f -size +0c 2>/dev/null | head -n 1)
if [ -n "$f" ] && ! cp --reflink=always "$f" "$t/.ferrumtix-probe" 2>/dev/null; then
  need=$(du -skc "$@" 2>/dev/null | tail -n 1 | cut -f1); free=$(df -Pk "$t" | awk 'NR==2 {print $4}')
  if [ "${need:-0}" -gt "${free:-0}" ]; then rm -f "$t/.ferrumtix-probe"; rmdir "$t"; echo "@@space"; exit 4; fi
fi
rm -f "$t/.ferrumtix-probe"
echo "restoring to $t"
r=0
for p in "$@"; do mkdir -p "$t/$(dirname "$p")" && cp -a --reflink=auto "$p" "$t/$(dirname "$p")/" || r=1; done
chown --reference="$S" "$t" 2>/dev/null; chmod --reference="$S" "$t" 2>/dev/null
if command -v synoacltool >/dev/null 2>&1 && synoacltool -get "$S" 2>/dev/null | grep -q 'ACL version'; then
  find "$t" ! -type l -exec synoacltool -enforce-inherit {} \; >/dev/null 2>&1 || echo "permissions of the shared folder could not be applied everywhere"
fi
echo "$(find "$t" -type f | wc -l | tr -d ' ') files restored"
exit $r`
	return s
}
