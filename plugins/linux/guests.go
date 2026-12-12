package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Gäste von Proxmox ändern (Kerne, Speicher, Autostart, Name) und klonen. Geändert wird nur, was
// sich unterscheidet, und nur, wenn der Gast noch so eingestellt ist, wie die Oberfläche ihn zeigte
// (digest). Was bei einer laufenden VM erst später wirkt, führt Proxmox selbst als vorgemerkt.

// GuestConfig sind die änderbaren Einstellungen eines Gasts, Vorgemerktes schon eingerechnet.
type GuestConfig struct {
	Name    string `json:"name"`
	Cores   int    `json:"cores"`   // je Sockel; 0 bei LXC: alle des Knotens
	Sockets int    `json:"sockets"` // 0 bei LXC
	Memory  int    `json:"memory"`  // MiB
	Swap    int    `json:"swap"`    // MiB, nur LXC
	Balloon int    `json:"balloon"` // MiB, Untergrenze einer VM; 0: keine
	Onboot  bool   `json:"onboot"`
	Order   int    `json:"order"` // Reihenfolge beim Start, -1: keine
	Digest  string `json:"digest"`
	// Pending sind die Namen der Einstellungen, die erst nach dem nächsten Start gelten.
	Pending []string `json:"pending"`
	// MaxCores und MaxMemory (MiB) sind, was der Knoten hat; 0: unbekannt.
	MaxCores  int `json:"maxCores"`
	MaxMemory int `json:"maxMemory"`

	startup string // ganze Angabe, für up und down
	vcpus   int
}

// GuestSet sind gewünschte Änderungen; was fehlt, bleibt.
type GuestSet struct {
	Name   *string `json:"name,omitempty"`
	Cores  *int    `json:"cores,omitempty"`
	Memory *int    `json:"memory,omitempty"`
	Swap   *int    `json:"swap,omitempty"`
	Onboot *bool   `json:"onboot,omitempty"`
	Order  *int    `json:"order,omitempty"`
	Digest string  `json:"digest"`
}

// GuestClone ist ein gewünschter Klon.
type GuestClone struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Linked  bool   `json:"linked,omitempty"` // nur von Vorlagen
	Storage string `json:"storage,omitempty"`
}

var errGuestChanged = errors.New("guest_changed")
var errTooMuch = errors.New("guest_too_much")

// Namen von Gästen sind Rechnernamen.
var validGuestName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
var validDigest = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (s *GuestSet) valid() bool {
	in := func(p *int, lo, hi int) bool { return p == nil || (*p >= lo && *p <= hi) }
	return s != nil && validDigest.MatchString(s.Digest) &&
		(s.Name == nil || (len(*s.Name) <= 253 && validGuestName.MatchString(*s.Name))) &&
		in(s.Cores, 0, 8192) && in(s.Memory, 16, 64<<20) && in(s.Swap, 0, 64<<20) && in(s.Order, -1, 9999)
}

// changes nennt die Änderungen für das Protokoll.
func (s *GuestSet) changes() string {
	var out []string
	num := func(k string, p *int) {
		if p != nil {
			out = append(out, k+"="+strconv.Itoa(*p))
		}
	}
	num("cores", s.Cores)
	num("memory", s.Memory)
	num("swap", s.Swap)
	if s.Onboot != nil {
		out = append(out, "onboot="+strconv.FormatBool(*s.Onboot))
	}
	num("order", s.Order)
	if s.Name != nil {
		out = append(out, "name="+*s.Name)
	}
	return strings.Join(out, " ")
}

// configCommand liest die Einstellungen samt Vorgemerktem. printf statt echo: echo machte aus \n in
// einer Beschreibung einen Umbruch und damit das JSON ungültig.
func configCommand(typ string, id int) string {
	base := "/nodes/localhost/" + typ + "/" + strconv.Itoa(id)
	return `c=$(pvesh get ` + base + `/config --output-format json) || exit 1
echo "@@config"; printf '%s\n' "$c"
echo "@@pending"; pvesh get ` + base + `/pending --output-format json
echo; true`
}

func parseGuestConfig(typ, out string) (GuestConfig, error) {
	sec := sections(out)
	var raw map[string]any
	dec := json.NewDecoder(strings.NewReader(sec["config"]))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return GuestConfig{}, errors.New("unreadable configuration")
	}
	str := func(k string) string {
		if raw[k] == nil {
			return ""
		}
		return fmt.Sprint(raw[k])
	}
	num := func(k string, def int) int {
		if n, err := strconv.Atoi(str(k)); err == nil {
			return n
		}
		return def
	}
	c := GuestConfig{Name: str("name"), Cores: num("cores", 1), Sockets: num("sockets", 1), Balloon: num("balloon", 0),
		Onboot: str("onboot") == "1", Order: -1, Digest: str("digest"), Pending: []string{}, startup: str("startup"), vcpus: num("vcpus", 0)}
	// memory ist eine Zahl oder "current=<zahl>".
	c.Memory, _ = strconv.Atoi(strings.TrimPrefix(str("memory"), "current="))
	if c.Memory == 0 {
		c.Memory = 512
	}
	if typ == "lxc" {
		c.Name, c.Cores, c.Sockets, c.Swap, c.Balloon = str("hostname"), num("cores", 0), 0, num("swap", 512), 0
	}
	for _, f := range strings.Split(c.startup, ",") {
		f = strings.TrimPrefix(strings.TrimSpace(f), "order=")
		if n, err := strconv.Atoi(f); err == nil {
			c.Order = n
		}
	}
	var pend []struct {
		Key     string
		Pending any
		Delete  any
	}
	json.Unmarshal([]byte(sec["pending"]), &pend)
	for _, p := range pend {
		if p.Pending != nil || p.Delete != nil {
			c.Pending = append(c.Pending, p.Key)
		}
	}
	sort.Strings(c.Pending)
	return c, nil
}

// guestConfig liest die Einstellungen eines Gasts.
func (m *monitor) guestConfig(ctx context.Context, h Host, typ string, id int) (GuestConfig, error) {
	if !validGuest(typ, id) {
		return GuestConfig{}, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return GuestConfig{}, err
	}
	defer s.Close()
	return m.readGuest(ctx, s, typ, id)
}

func (m *monitor) readGuest(ctx context.Context, s *session, typ string, id int) (GuestConfig, error) {
	out, err := s.root(ctx, configCommand(typ, id))
	if err != nil {
		return GuestConfig{}, err
	}
	c, err := parseGuestConfig(typ, out)
	if p := m.get(s.h.ID).Probe; p != nil {
		c.MaxCores, c.MaxMemory = p.CPUs, int(p.MemTotal>>20)
	}
	return c, err
}

// setCommand baut den Befehl aus dem, was sich wirklich ändert; leer, wenn nichts.
func (c GuestConfig) setCommand(typ string, id int, s *GuestSet) (string, error) {
	if c.Digest != s.Digest {
		return "", errGuestChanged
	}
	lxc := typ == "lxc"
	var args, del []string
	add := func(k, v string) { args = append(args, "--"+k+" "+shQuote(v)) }
	if s.Cores != nil && *s.Cores != c.Cores {
		total := *s.Cores * max(1, c.Sockets)
		switch {
		case *s.Cores == 0 && lxc:
			del = append(del, "cores")
		case *s.Cores == 0:
			return "", errBadAction
		case c.MaxCores > 0 && total > c.MaxCores:
			return "", errTooMuch // eine solche VM startete nicht mehr
		default:
			add("cores", strconv.Itoa(*s.Cores))
			if c.vcpus > total {
				add("vcpus", strconv.Itoa(total))
			}
		}
	}
	if s.Memory != nil && *s.Memory != c.Memory {
		if c.MaxMemory > 0 && *s.Memory > c.MaxMemory {
			return "", errTooMuch
		}
		add("memory", strconv.Itoa(*s.Memory))
		if c.Balloon > *s.Memory {
			add("balloon", strconv.Itoa(*s.Memory)) // sonst lehnt Proxmox die Änderung ab
		}
	}
	if lxc && s.Swap != nil && *s.Swap != c.Swap {
		add("swap", strconv.Itoa(*s.Swap))
	}
	if s.Onboot != nil && *s.Onboot != c.Onboot {
		add("onboot", map[bool]string{true: "1", false: "0"}[*s.Onboot])
	}
	if s.Order != nil && *s.Order != c.Order {
		var parts []string
		if *s.Order >= 0 {
			parts = append(parts, "order="+strconv.Itoa(*s.Order))
		}
		for _, f := range strings.Split(c.startup, ",") { // Wartezeiten bleiben
			if f = strings.TrimSpace(f); strings.HasPrefix(f, "up=") || strings.HasPrefix(f, "down=") {
				parts = append(parts, f)
			}
		}
		if len(parts) == 0 {
			del = append(del, "startup")
		} else {
			add("startup", strings.Join(parts, ","))
		}
	}
	if s.Name != nil && *s.Name != c.Name {
		add(map[bool]string{true: "hostname", false: "name"}[lxc], *s.Name)
	}
	if len(del) > 0 {
		add("delete", strings.Join(del, ","))
	}
	if len(args) == 0 {
		return "", nil
	}
	return guestTool(typ) + " set " + strconv.Itoa(id) + " " + strings.Join(args, " ") + " --digest " + c.Digest, nil
}

func guestTool(typ string) string {
	if typ == "lxc" {
		return "pct"
	}
	return "qm"
}

// cloneCommand baut den Befehl für einen Klon. Einen laufenden Container kopiert Proxmox nur aus
// einem Snapshot: den legt der Befehl an und räumt ihn danach weg. Der Klon übernähme auch den
// Autostart; er bleibt aus, damit nach einem Neustart des Knotens nicht zwei gleiche Rechner mit
// derselben festen Adresse laufen.
func cloneCommand(r actionRequest) (string, bool) {
	c := r.Clone
	if c == nil || !validGuest(r.Type, c.ID) || c.ID == r.ID || len(c.Name) > 253 || !validGuestName.MatchString(c.Name) ||
		(c.Storage != "" && (c.Linked || !validStorage.MatchString(c.Storage))) {
		return "", false
	}
	tool, from, to := guestTool(r.Type), strconv.Itoa(r.ID), strconv.Itoa(c.ID)
	cmd := tool + " clone " + from + " " + to + map[bool]string{true: " --hostname ", false: " --name "}[r.Type == "lxc"] + shQuote(c.Name)
	if c.Linked {
		cmd += " --full 0"
	} else {
		cmd += " --full 1"
	}
	if c.Storage != "" {
		cmd += " --storage " + shQuote(c.Storage)
	}
	off := tool + " set " + to + " --onboot 0"
	if r.Type == "lxc" && !c.Linked {
		return `if pct status ` + from + ` | grep -q running; then
s=fnx_clone_$(date +%Y%m%d_%H%M%S)
pct snapshot ` + from + ` $s --description FerrumNix || exit 1
` + cmd + ` --snapname $s; r=$?
pct delsnapshot ` + from + ` $s
[ $r = 0 ] || exit $r
else
` + cmd + ` || exit $?
fi
` + off, true
	}
	return cmd + " && " + off, true
}

// nextID fragt Proxmox nach der nächsten freien Nummer.
func (s *session) nextID(ctx context.Context) (map[string]int, error) {
	out, err := s.root(ctx, "pvesh get /cluster/nextid --output-format json")
	if err != nil {
		return nil, err
	}
	n, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(out), `"`))
	return map[string]int{"id": n}, nil
}
