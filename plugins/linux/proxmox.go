package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Proxmox VE: Gäste (VM und LXC), Snapshots, Speicher und Sicherungen. Gelesen über pvesh, bedient
// über qm, pct und vzdump, alles auf dem Knoten selbst per SSH und mit root bzw. sudo. Deshalb
// zeigt ein Gerät nur die Gäste seines eigenen Knotens; weitere Knoten eines Verbunds sind eigene
// Geräte.

// Guest ist eine VM (qemu) oder ein Container (lxc).
type Guest struct {
	ID       int     `json:"id"`
	Type     string  `json:"type"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	CPU      float64 `json:"cpu"` // Anteil 0 bis 1 der zugewiesenen Kerne
	CPUs     float64 `json:"cpus"`
	Mem      int64   `json:"mem"`
	MaxMem   int64   `json:"maxMem"`
	MaxDisk  int64   `json:"maxDisk"`
	Uptime   int64   `json:"uptime"`
	Tags     string  `json:"tags,omitempty"`
	Template bool    `json:"template,omitempty"`
	Lock     string  `json:"lock,omitempty"`
}

// PVEStorage ist ein Speicher des Knotens.
type PVEStorage struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Used   int64  `json:"used"`
	Total  int64  `json:"total"`
	Active bool   `json:"active"`
	Backup bool   `json:"backup"` // nimmt Sicherungen auf
	// Images und Rootdir: nimmt Platten von VMs bzw. von Containern auf.
	Images  bool `json:"images"`
	Rootdir bool `json:"rootdir"`
}

// PVETask ist ein Lauf einer Sicherung.
type PVETask struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end,omitzero"`
	Status string    `json:"status"`
	ID     string    `json:"id"`
	User   string    `json:"user"`
}

// Proxmox ist die Antwort für die Oberfläche.
type Proxmox struct {
	Version string       `json:"version"`
	Node    string       `json:"node"`
	Guests  []Guest      `json:"guests"`
	Storage []PVEStorage `json:"storage"`
	Backups []PVETask    `json:"backups"`
}

const proxmoxCommand = `g=$(pvesh get /cluster/resources --type vm --output-format json) || exit 1
echo "@@node"; hostname -s
echo "@@version"; pveversion | cut -d/ -f2
echo "@@guests"; printf '%s\n' "$g"
echo "@@storage"; pvesh get /nodes/localhost/storage --output-format json
echo; echo "@@tasks"; pvesh get /nodes/localhost/tasks --typefilter vzdump --limit 10 --output-format json
true`

func (s *session) proxmox(ctx context.Context) (Proxmox, error) {
	out, err := s.root(ctx, proxmoxCommand)
	return parseProxmox(out), err
}

func parseProxmox(out string) Proxmox {
	sec := sections(out)
	p := Proxmox{Node: strings.TrimSpace(sec["node"]), Version: strings.TrimSpace(sec["version"]), Guests: []Guest{}, Storage: []PVEStorage{}, Backups: []PVETask{}}
	p.Guests = parseGuests(sec["guests"], p.Node)
	var st []struct {
		Storage, Type, Content string
		Used, Total            json.Number
		Active                 int
	}
	json.Unmarshal([]byte(sec["storage"]), &st)
	for _, x := range st {
		used, _ := x.Used.Float64()
		total, _ := x.Total.Float64()
		p.Storage = append(p.Storage, PVEStorage{Name: x.Storage, Type: x.Type, Used: int64(used), Total: int64(total), Active: x.Active == 1,
			Backup: strings.Contains(x.Content, "backup"), Images: strings.Contains(x.Content, "images"), Rootdir: strings.Contains(x.Content, "rootdir")})
	}
	sort.Slice(p.Storage, func(i, j int) bool { return p.Storage[i].Name < p.Storage[j].Name })
	var tasks []struct {
		StartTime, EndTime int64
		Status, ID, User   string
	}
	json.Unmarshal([]byte(sec["tasks"]), &tasks)
	for _, t := range tasks {
		x := PVETask{Start: time.Unix(t.StartTime, 0), Status: t.Status, ID: t.ID, User: t.User}
		if t.EndTime > 0 {
			x.End = time.Unix(t.EndTime, 0)
		}
		p.Backups = append(p.Backups, x)
	}
	return p
}

// parseGuests liest die Gäste eines Knotens aus der Liste des Verbunds.
func parseGuests(s, node string) []Guest {
	var res []struct {
		VMID                 int
		Type, Name, Status   string
		Node, Tags, Lock     string
		CPU, MaxCPU          float64
		Mem, MaxMem, MaxDisk float64
		Uptime               int64
		Template             int
	}
	json.Unmarshal([]byte(s), &res)
	out := []Guest{}
	for _, g := range res {
		if (g.Type != "qemu" && g.Type != "lxc") || (node != "" && g.Node != node) {
			continue
		}
		out = append(out, Guest{ID: g.VMID, Type: g.Type, Name: g.Name, Status: g.Status, CPU: g.CPU, CPUs: g.MaxCPU, Mem: int64(g.Mem),
			MaxMem: int64(g.MaxMem), MaxDisk: int64(g.MaxDisk), Uptime: g.Uptime, Tags: g.Tags, Template: g.Template == 1, Lock: g.Lock})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Snapshot ist ein Snapshot eines Gasts.
type Snapshot struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	At          time.Time `json:"at,omitzero"`
	Parent      string    `json:"parent,omitempty"`
}

var validSnapshot = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,39}$`)
var validStorage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}$`)

func validGuest(typ string, id int) bool {
	return (typ == "qemu" || typ == "lxc") && id >= 100 && id <= 999999999
}

// snapshots liest die Snapshots eines Gasts, neueste zuerst.
func (m *monitor) snapshots(ctx context.Context, h Host, typ string, id int) ([]Snapshot, error) {
	if !validGuest(typ, id) {
		return nil, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	out, err := s.root(ctx, "pvesh get /nodes/localhost/"+typ+"/"+strconv.Itoa(id)+"/snapshot --output-format json")
	if err != nil {
		return nil, err
	}
	return parseSnapshots(out), nil
}

func parseSnapshots(out string) []Snapshot {
	var list []struct {
		Name, Description, Parent string
		SnapTime                  int64
	}
	json.Unmarshal([]byte(out), &list)
	res := []Snapshot{}
	for _, x := range list {
		if x.Name == "current" {
			continue // der laufende Stand, kein Snapshot
		}
		sn := Snapshot{Name: x.Name, Description: strings.TrimSpace(x.Description), Parent: x.Parent}
		if x.SnapTime > 0 {
			sn.At = time.Unix(x.SnapTime, 0)
		}
		res = append(res, sn)
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].At.After(res[j].At) })
	return res
}

// guestCommand baut den Befehl für eine Aktion an einem Gast.
func guestCommand(r actionRequest) (string, bool) {
	if !validGuest(r.Type, r.ID) {
		return "", false
	}
	tool := guestTool(r.Type)
	id := strconv.Itoa(r.ID)
	switch r.Action {
	case "guest.start":
		return tool + " start " + id, true
	case "guest.shutdown":
		return tool + " shutdown " + id + " --timeout 180", true
	case "guest.stop":
		return tool + " stop " + id, true
	case "guest.reboot":
		return tool + " reboot " + id, true
	case "guest.clone":
		return cloneCommand(r)
	case "guest.backup":
		if !validStorage.MatchString(r.Storage) {
			return "", false
		}
		return "vzdump " + id + " --mode snapshot --compress zstd --storage " + shQuote(r.Storage), true
	}
	if !validSnapshot.MatchString(r.Name) || r.Name == "current" {
		return "", false
	}
	switch r.Action {
	case "guest.snapshot":
		return tool + " snapshot " + id + " " + shQuote(r.Name) + " --description " + shQuote("FerrumNix"), true
	case "guest.rollback":
		return tool + " rollback " + id + " " + shQuote(r.Name), true
	case "guest.delsnapshot":
		return tool + " delsnapshot " + id + " " + shQuote(r.Name), true
	}
	return "", false
}
