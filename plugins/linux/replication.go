package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Replikation von Snapshot Replication: Pläne zeigen und eine Übertragung sofort starten. Pläne
// anlegen, ändern und umschalten bleibt in DSM. Auch diese Schnittstelle (SYNO.DR.Plan)
// dokumentiert Synology nicht; Felder nach öffentlichen Projekten, die sie benutzen.

var (
	errReplicaBusy = errors.New("replica_running")
	errReplicaNot  = errors.New("replica_not_possible")
	errSnapLocked  = errors.New("snapshot_locked")
)

// Replica ist ein Plan. Sends: dieses Gerät ist die Quelle.
type Replica struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	LUN     bool        `json:"lun,omitempty"`
	Sends   bool        `json:"sends"`
	Peer    string      `json:"peer,omitempty"`
	Local   bool        `json:"local,omitempty"` // auf ein anderes Volume desselben Geräts
	CanSync bool        `json:"canSync"`
	Next    int64       `json:"next,omitempty"`
	Percent int         `json:"percent"` // -1: unbekannt
	Running *ReplicaRun `json:"running,omitempty"`
	Last    *ReplicaRun `json:"last,omitempty"`

	encrypted bool
	names     []string // wie die Freigabe an beiden Enden heißt
	needed    []string // Snapshots, auf denen die nächste Übertragung aufbaut
}

// ReplicaRun ist eine Übertragung.
type ReplicaRun struct {
	Begin  int64 `json:"begin,omitempty"`
	Finish int64 `json:"finish,omitempty"`
	OK     bool  `json:"ok"`
	Size   int64 `json:"size,omitempty"`
}

const replicaAPI = "SYNO.DR.Plan"

func replicasAPI() string {
	return webAPI(replicaAPI, "list", 1, "additional", `["sync_policy","sync_report","main_site_info","dr_site_info","can_do","op_info","retention_lock_report"]`)
}

func parseReplicas(out string) ([]Replica, error) {
	data, err := parseWebAPI(out)
	if err != nil {
		return nil, err
	}
	type site struct {
		Hostname   string `json:"hostname"`
		NodeID     string `json:"node_id"`
		TargetID   string `json:"target_id"`
		TargetName string `json:"target_name"`
	}
	type record struct {
		Begin   int64   `json:"begin_time"`
		Finish  int64   `json:"finish_time"`
		Done    bool    `json:"is_done"`
		OK      bool    `json:"is_success"`
		Size    float64 `json:"sync_size_byte"`
		Version string  `json:"snapshot_version"`
	}
	var r struct {
		Plans []struct {
			ID         string `json:"plan_id"`
			Role       int    `json:"role"`
			TargetID   string `json:"target_id"`
			TargetType int    `json:"target_type"`
			Additional struct {
				Can struct {
					Sync bool `json:"can_sync"`
				} `json:"can_do"`
				Main site `json:"main_site_info"`
				DR   site `json:"dr_site_info"`
				Op   struct {
					Progress struct {
						Percentage float64 `json:"percentage"`
					} `json:"op_progress"`
				} `json:"op_info"`
				Policy struct {
					Enabled   bool  `json:"enabled"`
					Encrypted bool  `json:"is_send_encrypted"`
					Next      int64 `json:"next_trigger_time"`
				} `json:"sync_policy"`
				Report struct {
					Recent  []record `json:"recent_records"`
					Syncing *record  `json:"syncing_record"`
				} `json:"sync_report"`
				Retention struct {
					Last string `json:"last_snapshot"`
				} `json:"retention_lock_report"`
			} `json:"additional"`
		} `json:"plans"`
	}
	if json.Unmarshal(data, &r) != nil {
		return nil, errDSM
	}
	res := []Replica{}
	for _, x := range r.Plans {
		if x.ID == "" {
			continue
		}
		a := x.Additional
		p := Replica{ID: x.ID, LUN: x.TargetType == 1, Sends: x.Role == 1, Percent: int(a.Op.Progress.Percentage),
			Local: a.Main.NodeID != "" && a.Main.NodeID == a.DR.NodeID, encrypted: a.Policy.Encrypted,
			names: []string{x.TargetID, a.Main.TargetID, a.Main.TargetName, a.DR.TargetID, a.DR.TargetName}}
		here, peer := a.Main, a.DR
		if !p.Sends {
			here, peer = peer, here
		}
		p.Name, p.Peer = here.TargetName, peer.Hostname
		if p.Name == "" {
			p.Name = x.TargetID
		}
		if a.Policy.Enabled {
			p.Next = a.Policy.Next
		}
		run := func(c record) *ReplicaRun {
			return &ReplicaRun{Begin: c.Begin, Finish: c.Finish, OK: c.OK, Size: int64(c.Size)}
		}
		need := func(v string) {
			if v != "" {
				p.needed = append(p.needed, v)
			}
		}
		need(a.Retention.Last)
		if c := a.Report.Syncing; c != nil && !c.Done {
			p.Running = run(*c)
			need(c.Version)
		}
		// Die Reihenfolge der Einträge ist nicht zugesichert.
		recent := slices.Clone(a.Report.Recent)
		slices.SortFunc(recent, func(a, b record) int { return int(b.Begin - a.Begin) })
		for _, c := range recent {
			if c.Done && p.Last == nil {
				p.Last = run(c)
			}
			if c.Done && c.OK {
				need(c.Version)
				break
			}
		}
		p.CanSync = p.Sends && a.Can.Sync && p.Running == nil
		res = append(res, p)
	}
	slices.SortFunc(res, func(a, b Replica) int {
		return strings.Compare(strings.ToLower(a.Name+"\x00"+a.Peer), strings.ToLower(b.Name+"\x00"+b.Peer))
	})
	return res, nil
}

// markNeeded kennzeichnet die Snapshots einer Freigabe, die eine Replikation noch braucht. Fehlt der
// letzte gemeinsame Stand, müsste DSM alles neu übertragen.
func markNeeded(list []ShareSnapshot, share string, plans []Replica) {
	for _, p := range plans {
		if p.LUN || !slices.Contains(p.names, share) {
			continue
		}
		for i := range list {
			list[i].Replica = list[i].Replica || slices.Contains(p.needed, list[i].Time)
		}
	}
}

// snapshotsCommand liest die Snapshots einer Freigabe und die Pläne in einem Zug. Ohne das Paket
// Snapshot Replication antwortet DSM auf die zweite Frage mit einem Fehler; dann gibt es keine Pläne.
func snapshotsCommand(share string) string {
	return `echo "@@snapshots"; ` + snapshotsAPI(share) + `; echo; echo "@@replicas"; ` + replicasAPI() + "; true"
}

func parseSnapshotsAndPlans(share, out string) ([]ShareSnapshot, error) {
	sec := sections(out)
	list, err := parseShareSnapshots(sec["snapshots"])
	if err != nil {
		return nil, err
	}
	plans, _ := parseReplicas(sec["replicas"])
	markNeeded(list, share, plans)
	return list, nil
}

func (m *monitor) replicas(ctx context.Context, h Host) ([]Replica, error) {
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	out, err := s.root(ctx, replicasAPI())
	if err != nil {
		return nil, err
	}
	return parseReplicas(out)
}

var validPlan = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z-]{7,63}$`)

// replicaSync baut den Aufruf: DSM macht einen Snapshot und überträgt ihn. Nicht gesperrt, damit
// ihn die Aufbewahrung des Plans wieder wegräumt; verschlüsselt, wie der Plan es vorgibt.
func replicaSync(out, id string) (string, error) {
	plans, err := parseReplicas(out)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(plans, func(p Replica) bool { return p.ID == id })
	switch {
	case i < 0 || !plans[i].Sends:
		return "", errReplicaNot
	case plans[i].Running != nil:
		return "", errReplicaBusy
	case !plans[i].CanSync:
		return "", errReplicaNot
	}
	return webAPI(replicaAPI, "sync", 1, "plan_id", jsonText(id), "nowait", "true", "auto_remove", "true", "is_snapshot_locked", "false",
		"is_send_encrypted", jsonText(plans[i].encrypted), "sync_description", jsonText(snapOwner)), nil
}
