package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Synology DSM: Pakete, Freigaben und Meldung neuer Fassungen. Eine neue Fassung von DSM wird nur
// gemeldet, nie von hier aus eingespielt.

// DSMPackage ist ein installiertes Paket.
type DSMPackage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Running bool   `json:"running"`
	Update  string `json:"update,omitempty"`
}

// DSM ist die Antwort für die Oberfläche.
type DSM struct {
	Packages []DSMPackage `json:"packages"`
	Shares   []DSMShare   `json:"shares"`
	Proxy    []ProxyRule  `json:"proxy"` // nil: DSM hat nicht wie erwartet geantwortet
	Update   string       `json:"update,omitempty"`
	NoRoot   bool         `json:"noRoot,omitempty"` // ohne sudo: Freigaben und Updates fehlen
}

// dsmPackagesScript liest die Pakete aus ihren INFO-Dateien (ohne root). Die Datei "enabled"
// liegt neben einem Paket, solange es laufen soll.
const dsmPackagesScript = "# ferrumtix:dsm\n" + pathPrefix + `
for d in /var/packages/*/; do [ -r "$d/INFO" ] || continue; n=${d%/}; n=${n##*/}
  echo "pkg|$n|$(sed -n 's/^displayname="\(.*\)"/\1/p' "$d/INFO" | head -n1)|$(sed -n 's/^version="\(.*\)"/\1/p' "$d/INFO" | head -n1)|$([ -e "$d/enabled" ] && echo 1)"; done
true
`

// dsmRootCommand: was root braucht.
const dsmRootCommand = `echo "@@updates"; synopkg checkupdateall 2>/dev/null
echo; echo "@@dsm"; synoupgrade --check 2>&1 | head -n 5
echo; echo "@@shares"; synoshare --enum ALL 2>/dev/null
true`

func (s *session) dsm(ctx context.Context) (DSM, error) {
	out, err := s.script(ctx, dsmPackagesScript)
	if err != nil {
		return DSM{}, err
	}
	d := DSM{Packages: parseDSMPackages(out), Shares: []DSMShare{}}
	root, err := s.root(ctx, dsmRootCommand+"\necho; echo \"@@shareinfo\"; "+sharesAPI+"\necho; echo \"@@proxy\"; "+proxyListAPI+"\ntrue")
	if err != nil {
		d.NoRoot = true
		return d, nil
	}
	d.addRoot(root)
	return d, nil
}

func parseDSMPackages(out string) []DSMPackage {
	res := []DSMPackage{}
	for _, l := range lines(out) {
		f := strings.Split(l, "|")
		if len(f) != 5 || f[0] != "pkg" {
			continue
		}
		p := DSMPackage{ID: f[1], Name: f[2], Version: f[3], Running: f[4] == "1"}
		if p.Name == "" {
			p.Name = p.ID
		}
		res = append(res, p)
	}
	sort.Slice(res, func(i, j int) bool { return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name) })
	return res
}

// dsmUpdates liest die Updates der Pakete: ein JSON-Feld mit id und version.
func dsmUpdates(s string) map[string]string {
	var list []struct{ ID, Version string }
	i, j := strings.IndexByte(s, '['), strings.LastIndexByte(s, ']')
	out := map[string]string{}
	if i < 0 || j < i || json.Unmarshal([]byte(s[i:j+1]), &list) != nil {
		return out
	}
	for _, x := range list {
		if x.ID != "" {
			out[x.ID] = x.Version
		}
	}
	return out
}

// dsmNewVersion liest die Meldung über eine neue Fassung von DSM; ohne eine ist sie leer.
func dsmNewVersion(s string) string {
	for _, l := range lines(s) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Available update:"); ok {
			v, _, _ = strings.Cut(v, ", patch type")
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (d *DSM) addRoot(out string) {
	sec := sections(out)
	up := dsmUpdates(sec["updates"])
	for i := range d.Packages {
		d.Packages[i].Update = up[d.Packages[i].ID]
	}
	d.Update = dsmNewVersion(sec["dsm"])
	d.Proxy, _ = parseProxy(sec["proxy"])
	if list, err := parseShares(sec["shareinfo"]); err == nil {
		d.Shares = list
		return
	}
	// Sonst wenigstens die Namen.
	listed := false
	for _, l := range lines(sec["shares"]) {
		l = strings.TrimSpace(l)
		switch {
		case strings.Contains(l, "Listed:"):
			listed = true
		case listed:
			d.Shares = append(d.Shares, DSMShare{Name: l})
		}
	}
}

var validPackage = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,99}$`)

func packageCommand(r actionRequest) (string, bool) {
	verb, ok := map[string]string{"package.start": "start", "package.stop": "stop", "package.restart": "restart"}[r.Action]
	if !ok || !validPackage.MatchString(r.Name) {
		return "", false
	}
	return "synopkg " + verb + " " + shQuote(r.Name), true
}
