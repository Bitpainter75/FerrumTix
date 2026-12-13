package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Herunterladen aus einem Snapshot. Das Gerät schreibt die Auswahl als tar in die SSH-Verbindung,
// daraus entsteht im Durchlauf das ZIP: nirgends liegt eine Zwischendatei. Eine einzelne Datei kommt
// so, wie sie ist. Der Browser lädt über einen Link; die Auswahl ist dafür zu lang, deshalb prüft
// prepare sie vorher und gibt einen kurzlebigen Schlüssel aus.

var errOnlyLinks = errors.New("only_links")

const (
	downloadTTL = 5 * time.Minute
	maxPending  = 200
)

type snapDownload struct {
	host, share, snap string
	paths             []string
	user              int64
	file              bool   // eine einzelne Datei, kein ZIP
	name              string // Name beim Speichern
	expires           time.Time
}

type downloadStore struct {
	mu sync.Mutex
	m  map[string]snapDownload
}

func (s *downloadStore) put(d snapDownload) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.m {
		if now.After(v.expires) {
			delete(s.m, k)
		}
	}
	if len(s.m) >= maxPending {
		return "", errBusy
	}
	if s.m == nil {
		s.m = map[string]snapDownload{}
	}
	d.expires = now.Add(downloadTTL)
	tok := rand.Text()
	s.m[tok] = d
	return tok, nil
}

// get gilt bis zum Ablauf, nicht nur einmal: manche Browser fragen eine Datei zweimal an.
func (s *downloadStore) get(tok string, user int64) (snapDownload, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.m[tok]
	return d, ok && d.user == user && time.Now().Before(d.expires)
}

// snapSelect wechselt in den gemeinsamen Ordner der Auswahl und setzt sie als Argumente; ohne
// Symlink auf dem Weg und nur, wenn es alles gibt.
func snapSelect(share, snap string, paths []string) string {
	base, rest := restorePlan(paths)
	return snapEnter(share, snap) + "b=" + shQuote(base) + "\nset -- " + pathArgs(rest) + `
for p; do p=${p#./}; case "$p" in */*) enter "${b:+$b/}${p%/*}";; *) enter "$b";; esac; n=${p##*/}; [ -e "./$n" ] || [ -L "./$n" ] || { echo "@@gone"; exit 3; }; done
enter "$b"
`
}

// prepareCommand nennt, woraus die Auswahl besteht: d Ordner, f Dateien, l Verknüpfungen.
func prepareCommand(share, snap string, paths []string) string {
	return snapSelect(share, snap, paths) + `d=0; f=0; l=0
for p; do if [ -L "$p" ]; then l=$((l+1)); elif [ -d "$p" ]; then d=$((d+1)); elif [ -f "$p" ]; then f=$((f+1)); fi; done
echo "@@ok $d $f $l"`
}

// tarCommand: die Zeile @@ok steht vor dem Archiv. Mehrfach verlinkte Dateien kommen jedes Mal ganz,
// ein ZIP kennt solche Verweise nicht.
func tarCommand(share, snap string, paths []string) string {
	return snapSelect(share, snap, paths) + `echo "@@ok"
exec tar --format=gnu --hard-dereference --exclude=@eaDir -cf - "$@"`
}

func downloadName(d snapDownload) string {
	if len(d.paths) == 1 {
		if n := path.Base(d.paths[0]); d.file {
			return n
		} else {
			return n + ".zip"
		}
	}
	day := d.snap
	if p := strings.SplitN(d.snap, "-", 3); len(p) == 3 {
		day = strings.ReplaceAll(p[1], ".", "-") + " " + strings.ReplaceAll(p[2], ".", "-")
	}
	return d.share + " " + day + ".zip"
}

func (m *monitor) prepareDownload(ctx context.Context, h Host, share, snap string, paths []string, user int64) (string, snapDownload, error) {
	if !validRestore(actionRequest{Name: share, Text: snap, Folder: "x", Paths: paths}) {
		return "", snapDownload{}, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return "", snapDownload{}, err
	}
	defer s.Close()
	out, err := s.root(ctx, prepareCommand(share, snap, paths))
	if err != nil {
		return "", snapDownload{}, err
	}
	var dirs, files, links int
	if n, _ := fmt.Sscanf(strings.TrimSpace(out), "@@ok %d %d %d", &dirs, &files, &links); n != 3 {
		return "", snapDownload{}, errSnapGone
	}
	if dirs+files == 0 {
		return "", snapDownload{}, errOnlyLinks
	}
	_, rest := restorePlan(paths)
	d := snapDownload{host: h.ID, share: share, snap: snap, paths: paths, user: user, file: len(rest) == 1 && files == 1}
	if len(rest) == 1 {
		base, _ := restorePlan(paths)
		d.paths = []string{path.Join(base, rest[0])}
	}
	d.name = downloadName(d)
	tok, err := m.downloads.put(d)
	return tok, d, err
}

// stored sind Endungen, deren Inhalt schon gepackt ist; noch einmal packen kostet nur Zeit.
var stored = func() map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields("jpg jpeg png gif webp heic heif avif jxl cr2 cr3 nef arw raf rw2 mp4 m4v mov mkv webm avi mts m2ts wmv mp3 m4a aac ogg opus flac zip gz tgz bz2 xz zst 7z rar docx xlsx pptx odt ods odp epub jar apk") {
		m["."+e] = true
	}
	return m
}()

// serveDownload liefert die vorbereitete Auswahl aus. Bricht etwas nach dem Anfang ab, wird die
// Verbindung abgebrochen: so meldet der Browser einen Fehler statt eines halben Archivs.
func (m *monitor) serveDownload(w http.ResponseWriter, r *http.Request, h Host, d snapDownload) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	s, err := m.dial(ctx, h)
	if err != nil {
		fail(w, err)
		return
	}
	defer s.Close()
	line, stdin := sudoWrap(s.h, s.pw, pathPrefix+tarCommand(d.share, d.snap, d.paths))
	pr, pw := io.Pipe()
	errOut := &limitedBuffer{max: 16 << 10}
	done := make(chan error, 1)
	go func() {
		err := runSplit(ctx, s.c, line, stdin, pw, errOut)
		pw.CloseWithError(err) // nil heißt EOF
		done <- err
	}()
	// Danach nie mehr lesen und auf das Ende warten, bevor errOut gelesen wird.
	stop := func() error {
		pr.Close()
		cancel()
		return <-done
	}
	in := bufio.NewReaderSize(pr, 256<<10)
	if head, err := in.ReadString('\n'); err != nil || strings.TrimSpace(head) != "@@ok" {
		stop()
		switch {
		case sudoRefused(errOut.String()):
			fail(w, errNoSudo)
		case strings.TrimSpace(head) == "@@gone":
			fail(w, errSnapGone)
		default:
			fail(w, errConnect)
		}
		return
	}
	hd := w.Header()
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.name}))
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Type", "application/octet-stream")
	tr := tar.NewReader(in)
	if d.file {
		err = sendFile(w, tr)
	} else {
		hd.Set("Content-Type", "application/zip")
		err = tarToZip(w, tr)
	}
	if err == nil {
		// Auch der Rest des Stroms und das Ende von tar zählen: ein Lesefehler auf dem Gerät steht
		// erst dort.
		if _, err = io.Copy(io.Discard, in); err == nil {
			err = <-done
		} else {
			stop()
		}
	} else {
		stop()
	}
	if err != nil {
		if r.Context().Err() == nil {
			m.log.Warn("snapshot download failed", "host", h.ID, "error", errCode(err))
		}
		panic(http.ErrAbortHandler)
	}
}

func sendFile(w http.ResponseWriter, tr *tar.Reader) error {
	hdr, err := tr.Next()
	if err != nil {
		return err
	}
	if hdr.Typeflag != tar.TypeReg {
		return errSnapGone
	}
	w.Header().Set("Content-Length", strconv.FormatInt(hdr.Size, 10))
	_, err = io.Copy(w, tr)
	return err
}

// tarToZip schreibt Dateien und Ordner um; Verknüpfungen und Geräte fallen weg.
func tarToZip(w io.Writer, tr *tar.Reader) error {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) { return flate.NewWriter(out, flate.BestSpeed) })
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path.Clean(hdr.Name), "./")
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			continue
		}
		fh := &zip.FileHeader{Name: name, Modified: hdr.ModTime}
		switch hdr.Typeflag {
		case tar.TypeDir:
			fh.Name += "/"
			fh.SetMode(0o755 | fs.ModeDir)
		case tar.TypeReg, tar.TypeGNUSparse:
			fh.SetMode(0o644)
			if fh.Method = zip.Deflate; stored[strings.ToLower(path.Ext(name))] {
				fh.Method = zip.Store
			}
		default:
			continue
		}
		out, err := z.CreateHeader(fh)
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeDir {
			if _, err := io.Copy(out, tr); err != nil {
				return err
			}
		}
	}
	return z.Close()
}

// downloadRoutes: vorbereiten mit POST (steht so auch im Protokoll von FerrumNix), dann der Link.
func (a *api) downloadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/hosts/{id}/shares/{name}/download", func(w http.ResponseWriter, r *http.Request) {
		h, ok := a.hosts.get(r.PathValue("id"))
		if !ok {
			fail(w, errHostMissing)
			return
		}
		var in struct {
			Snapshot string   `json:"snapshot"`
			Paths    []string `json:"paths"`
		}
		if !decodeMax(w, r, &in, 2<<20) {
			return
		}
		user, _ := ferrumnix.UserFrom(r.Context())
		tok, d, err := a.mon.prepareDownload(r.Context(), h, r.PathValue("name"), in.Snapshot, in.Paths, user.UserID)
		if err != nil {
			fail(w, err)
			return
		}
		a.core.Audit(context.WithoutCancel(r.Context()), user, fmt.Sprintf("download from snapshot %s of %s on %s: %d selected", in.Snapshot, d.share, h.Name, len(in.Paths)))
		ferrumnix.WriteJSON(w, http.StatusOK, map[string]string{"token": tok, "name": d.name})
	})
	mux.HandleFunc("GET /api/downloads/{token}", func(w http.ResponseWriter, r *http.Request) {
		user, _ := ferrumnix.UserFrom(r.Context())
		d, ok := a.mon.downloads.get(r.PathValue("token"), user.UserID)
		if !ok {
			ferrumnix.WriteError(w, http.StatusNotFound, "download_expired")
			return
		}
		h, ok := a.hosts.get(d.host)
		if !ok {
			fail(w, errHostMissing)
			return
		}
		a.mon.serveDownload(w, r, h, d)
	})
}
