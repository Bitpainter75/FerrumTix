package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Host ist ein Gerät, das das Plugin per SSH prüft. Zugänge liegen nicht hier, sondern
// verschlüsselt im Kern: Schlüssel "ssh" (gemeinsam) oder "ssh:<id>", Kennwort "password:<id>".
type Host struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	Port     int        `json:"port"`
	User     string     `json:"user"`
	Auth     string     `json:"auth"` // key oder password
	HostKey  string     `json:"hostKey"`
	Created  time.Time  `json:"created"`
	Disabled bool       `json:"disabled,omitempty"`
	Tile     TileConfig `json:"tile,omitzero"`
	Alerts   *Alerts    `json:"alerts,omitempty"` // nil: defaultAlerts
	Updates  UpdatePlan `json:"updates,omitzero"`
	Tags     []string   `json:"tags,omitempty"`
	// Projects und Docker gehören zu den Projekten von docker compose (projects.go).
	Projects map[string]ProjectOpt `json:"projects,omitempty"`
	Docker   DockerPlan            `json:"docker,omitzero"`
}

var (
	validHostID = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)
	validUser   = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`)
	validAddr   = regexp.MustCompile(`^[a-zA-Z0-9.:\[\]-]{1,253}$`)
)

// Fehler der Geräteliste.
var (
	errHostExists  = errors.New("host_exists")
	errHostMissing = errors.New("host_not_found")
	errHostInvalid = errors.New("host_invalid")
)

// normalize prüft und ergänzt die Angaben.
func (h *Host) normalize() error {
	h.Name = strings.TrimSpace(h.Name)
	h.Address = strings.TrimSpace(h.Address)
	h.User = strings.TrimSpace(h.User)
	if h.ID == "" {
		h.ID = slug(h.Name)
	}
	if h.Port == 0 {
		h.Port = 22
	}
	if h.Auth == "" {
		h.Auth = "key"
	}
	h.Tags = cleanTags(h.Tags)
	if !validHostID.MatchString(h.ID) || h.Name == "" || len(h.Name) > 100 || !validAddr.MatchString(h.Address) ||
		h.Port < 1 || h.Port > 65535 || !validUser.MatchString(h.User) || (h.Auth != "key" && h.Auth != "password") {
		return errHostInvalid
	}
	return nil
}

// cleanTags lässt höchstens zehn Schlagwörter bis 30 Zeichen, jedes einmal (ohne Groß/Klein).
func cleanTags(in []string) []string {
	var out []string
	for _, t := range in {
		t = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if r == ',' || r < ' ' {
				return ' '
			}
			return r
		}, t)), " ")
		if r := []rune(t); len(r) > 30 {
			t = strings.TrimSpace(string(r[:30]))
		}
		if t != "" && len(out) < 10 && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, t) }) {
			out = append(out, t)
		}
	}
	return out
}

// slug macht aus einem Namen eine Kennung (Kleinbuchstaben, Ziffern, Bindestrich).
func slug(name string) string {
	repl := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "Ä", "ae", "Ö", "oe", "Ü", "ue")
	s := strings.ToLower(repl.Replace(strings.TrimSpace(name)))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-.")
	if len(out) > 63 {
		out = out[:63]
	}
	return out
}

// hostStore hält die Geräte in hosts.json im Datenordner.
type hostStore struct {
	mu    sync.Mutex
	path  string
	hosts []Host
}

func openHosts(dir string) (*hostStore, error) {
	s := &hostStore{path: filepath.Join(dir, "hosts.json"), hosts: []Host{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.hosts); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *hostStore) saveLocked() error {
	b, err := json.MarshalIndent(s.hosts, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *hostStore) list() []Host {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.hosts)
	slices.SortFunc(out, func(a, b Host) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func (s *hostStore) get(id string) (Host, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hosts {
		if h.ID == id {
			return h, true
		}
	}
	return Host{}, false
}

func (s *hostStore) add(h Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.hosts {
		if x.ID == h.ID {
			return errHostExists
		}
	}
	s.hosts = append(s.hosts, h)
	return s.saveLocked()
}

func (s *hostStore) update(h Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, x := range s.hosts {
		if x.ID == h.ID {
			h.Created = x.Created
			s.hosts[i] = h
			return s.saveLocked()
		}
	}
	return errHostMissing
}

// setTile speichert die Kachel eines Geräts oder, mit all, dieselben Angaben für alle Geräte (ob
// ein Gerät eine Kachel hat, bleibt dann je Gerät, wie es ist).
func (s *hostStore) setTile(id string, t TileConfig, all bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return errHostMissing
	}
	s.hosts[i].Tile = t
	if all {
		for j := range s.hosts {
			s.hosts[j].Tile.Fields = slices.Clone(t.Fields)
		}
	}
	return s.saveLocked()
}

// setUpdates speichert, wie ein Gerät Updates bekommt.
func (s *hostStore) setUpdates(id string, u UpdatePlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return errHostMissing
	}
	s.hosts[i].Updates = u
	return s.saveLocked()
}

// setAlerts speichert die Hinweise eines Geräts oder, mit all, für alle Geräte.
func (s *hostStore) setAlerts(id string, a Alerts, all bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.hosts {
		if s.hosts[i].ID == id || all {
			c := a
			// Die Grenzen einzelner Laufwerke gehören zu ihrem Server.
			if old := s.hosts[i].Alerts; s.hosts[i].ID != id {
				if c.Drives = nil; old != nil {
					c.Drives = old.Drives
				}
			}
			s.hosts[i].Alerts = &c
			found = found || s.hosts[i].ID == id
		}
	}
	if !found {
		return errHostMissing
	}
	return s.saveLocked()
}

func (s *hostStore) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return errHostMissing
	}
	s.hosts = slices.Delete(s.hosts, i, i+1)
	return s.saveLocked()
}
