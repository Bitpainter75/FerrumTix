package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bitpainter75/FerrumTix/sdk/ferrumnix"
)

// Neue Docker-Images: das Plugin vergleicht die Prüfsumme (Digest) des Images jedes Containers mit
// der, die die Registry für denselben Tag nennt. Es fragt nur nach, geladen wird nichts. Selbst
// gebaute Images und solche mit fester Prüfsumme haben nichts zu vergleichen.

// ImageState ist der Stand der Images eines Geräts.
type ImageState struct {
	Checked time.Time `json:"checked,omitzero"`
	Items   []Image   `json:"items"`
}

// Image ist ein Image mit den Containern, die es benutzen.
type Image struct {
	Ref        string   `json:"ref"`
	Containers []string `json:"containers"`
	State      string   `json:"state"` // current, new, local, unknown
	Error      string   `json:"error,omitempty"`
	digests    []string
}

// outdated sind die Container, für deren Image es ein neues gibt.
func (s *ImageState) outdated() []string {
	out := []string{}
	if s != nil {
		for _, i := range s.Items {
			if i.State == "new" {
				out = append(out, i.Containers...)
			}
		}
	}
	slices.Sort(out)
	return out
}

const imagesCommand = `# ferrumtix:images
c=$(docker ps -aq) || exit 1
[ -n "$c" ] || exit 0
echo "@@containers"; docker inspect --format '{{.Name}}|{{.Config.Image}}|{{.Image}}' $c
echo "@@images"; docker image inspect --format '{{.Id}}|{{json .RepoDigests}}' $(docker inspect --format '{{.Image}}' $c | sort -u) 2>/dev/null
true`

func parseImages(out string) []Image {
	sec := sections(out)
	digests := map[string][]string{}
	for _, l := range lines(sec["images"]) {
		id, raw, _ := strings.Cut(l, "|")
		var d []string
		json.Unmarshal([]byte(raw), &d)
		digests[id] = d
	}
	// Gleicher Name mit verschiedenem Image (einer der Container ist schon neu erstellt) zählt je
	// Image für sich.
	byKey, order := map[string]*Image{}, []string{}
	for _, l := range lines(sec["containers"]) {
		f := strings.Split(l, "|")
		if len(f) != 3 {
			continue
		}
		key := f[1] + "|" + f[2]
		if byKey[key] == nil {
			byKey[key] = &Image{Ref: f[1], digests: digests[f[2]]}
			order = append(order, key)
		}
		byKey[key].Containers = append(byKey[key].Containers, strings.TrimPrefix(f[0], "/"))
	}
	res := []Image{}
	for _, k := range order {
		slices.Sort(byKey[k].Containers)
		res = append(res, *byKey[k])
	}
	slices.SortFunc(res, func(a, b Image) int { return strings.Compare(a.Ref, b.Ref) })
	return res
}

// imageRef ist ein zerlegter Image-Name.
type imageRef struct{ registry, repo, tag string }

var (
	validRepo = regexp.MustCompile(`^[a-z0-9]+([._/-]+[a-z0-9]+)*$`)
	validTag  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	validReg  = regexp.MustCompile(`^[a-zA-Z0-9.-]+(:\d{1,5})?$`)
)

// parseRef zerlegt einen Image-Namen wie Docker: ohne Registry gilt Docker Hub, ohne Tag latest.
// Namen mit fester Prüfsumme und bloße IDs ergeben false.
func parseRef(s string) (imageRef, bool) {
	if s == "" || strings.Contains(s, "@") || strings.HasPrefix(s, "sha256:") {
		return imageRef{}, false
	}
	r := imageRef{registry: "registry-1.docker.io", tag: "latest"}
	if first, rest, ok := strings.Cut(s, "/"); ok && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.registry, s = first, rest
		if first == "docker.io" || first == "index.docker.io" {
			r.registry = "registry-1.docker.io"
		}
	}
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s, r.tag = s[:i], s[i+1:]
	}
	if r.registry == "registry-1.docker.io" && !strings.Contains(s, "/") {
		s = "library/" + s
	}
	r.repo = s
	return r, validRepo.MatchString(r.repo) && !strings.Contains(r.repo, "..") && validTag.MatchString(r.tag) && validReg.MatchString(r.registry)
}

// registryClient fragt Registrys; nur https, ohne Zugangsdaten.
type registryClient struct {
	http   *http.Client
	scheme string // im Test http
}

func newRegistryClient() *registryClient {
	return &registryClient{scheme: "https", http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 3 {
			return errors.New("redirect refused")
		}
		return nil
	}}}
}

var errRegistryAuth = errors.New("registry_auth")
var errRegistry = errors.New("registry_failed")

const manifestTypes = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

var bearerPart = regexp.MustCompile(`([a-z_]+)="([^"]*)"`)

// digest fragt die Prüfsumme eines Tags ab. HEAD zählt bei Docker Hub nicht gegen das Limit.
func (c *registryClient) digest(ctx context.Context, r imageRef) (string, error) {
	target := c.scheme + "://" + r.registry + "/v2/" + r.repo + "/manifests/" + r.tag
	head := func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", manifestTypes)
		req.Header.Set("User-Agent", "FerrumTix/"+version)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := c.http.Do(req)
		if err == nil {
			res.Body.Close()
		}
		return res, err
	}
	res, err := head("")
	if err != nil {
		return "", errRegistry
	}
	if res.StatusCode == http.StatusUnauthorized {
		token, err := c.token(ctx, res.Header.Get("WWW-Authenticate"), r.repo)
		if err != nil {
			return "", err
		}
		if res, err = head(token); err != nil {
			return "", errRegistry
		}
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return "", errRegistryAuth
	case res.StatusCode != http.StatusOK:
		return "", fmt.Errorf("%w: %d", errRegistry, res.StatusCode)
	}
	d := res.Header.Get("Docker-Content-Digest")
	if !strings.HasPrefix(d, "sha256:") {
		return "", errRegistry
	}
	return d, nil
}

// token holt ein Token ohne Anmeldung, wie es jeder Abruf öffentlicher Images tut.
func (c *registryClient) token(ctx context.Context, challenge, repo string) (string, error) {
	if !strings.HasPrefix(challenge, "Bearer ") {
		return "", errRegistryAuth
	}
	p := map[string]string{}
	for _, m := range bearerPart.FindAllStringSubmatch(challenge, -1) {
		p[m[1]] = m[2]
	}
	u, err := url.Parse(p["realm"])
	if err != nil || u.Scheme != c.scheme || u.Host == "" {
		return "", errRegistryAuth
	}
	q := u.Query()
	if p["service"] != "" {
		q.Set("service", p["service"])
	}
	q.Set("scope", "repository:"+repo+":pull")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", errRegistryAuth
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", errRegistry
	}
	defer res.Body.Close()
	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t) != nil {
		return "", errRegistryAuth
	}
	if t.Token == "" {
		t.Token = t.AccessToken
	}
	if t.Token == "" {
		return "", errRegistryAuth
	}
	return t.Token, nil
}

// compare trägt den Stand jedes Images ein, höchstens vier Anfragen zugleich.
func (c *registryClient) compare(ctx context.Context, items []Image) {
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range items {
		x := &items[i]
		ref, ok := parseRef(x.Ref)
		if !ok || len(x.digests) == 0 {
			x.State = "local"
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			d, err := c.digest(ctx, ref)
			switch {
			case err != nil:
				x.State, x.Error = "unknown", errRegistry.Error()
				if errors.Is(err, errRegistryAuth) {
					x.Error = errRegistryAuth.Error()
				}
			case slices.ContainsFunc(x.digests, func(s string) bool { return strings.HasSuffix(s, "@"+d) }):
				x.State = "current"
			default:
				x.State = "new"
			}
		}()
	}
	wg.Wait()
}

// checkImages prüft die Images eines Geräts mit Docker und meldet neue einmal.
func (m *monitor) checkImages(ctx context.Context, h Host) error {
	before := m.get(h.ID)
	if !before.Online || before.Probe == nil || !before.Probe.Docker || (!before.Probe.DockerSock && !canRoot(h, before)) {
		return errBadAction
	}
	s, err := m.open(ctx, h)
	if err != nil {
		return err
	}
	out, err := s.dockerRun(ctx, m.dockerDirect(h), imagesCommand)
	s.Close()
	if err != nil {
		return err
	}
	items := parseImages(out)
	m.registry.compare(ctx, items)
	m.mu.Lock()
	st, ok := m.status[h.ID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	next := &ImageState{Checked: m.now(), Items: items}
	// Antwortet eine Registry gerade nicht, gilt weiter, was zuletzt bekannt war.
	if st.Images != nil {
		for i, x := range next.Items {
			for _, o := range st.Images.Items {
				if x.State == "unknown" && o.Ref == x.Ref && slices.Equal(o.Containers, x.Containers) && o.State != "unknown" && x.Error != errRegistryAuth.Error() {
					next.Items[i].State = o.State
				}
			}
		}
	}
	var fresh []string
	known := st.Images.outdated()
	for _, c := range next.outdated() {
		if !slices.Contains(known, c) {
			fresh = append(fresh, c)
		}
	}
	st.Images = next
	m.status[h.ID] = st
	m.saveLocked()
	m.mu.Unlock()
	if cur, ok := m.hosts.get(h.ID); ok {
		h = cur
	}
	if len(fresh) > 0 && h.alerts().Images {
		more := ""
		if len(fresh) > 5 {
			more = fmt.Sprintf(" +%d", len(fresh)-5)
			fresh = fresh[:5]
		}
		m.send(ctx, []ferrumnix.Note{{Kind: "images_new", Vars: map[string]string{"host": h.Name, "names": strings.Join(fresh, ", ") + more}, Link: "hosts/" + h.ID + "/docker/images", Admins: true}})
	}
	return nil
}

// imagesNow läuft zusammen mit dem Zählen der Updates und nach einer Aktion an Projekten.
func (m *monitor) imagesNow(ctx context.Context, h Host) {
	if p := m.get(h.ID).Probe; p == nil || !p.Docker {
		return
	}
	if err := m.checkImages(ctx, h); err != nil {
		m.log.Info("images not checked", "error", err)
	}
}
