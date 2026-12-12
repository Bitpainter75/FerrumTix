package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Freigaben, Snapshots und Reverse Proxy von DSM über synowebapi, das Programm, mit dem DSM seine
// eigenen Schnittstellen auf der Befehlszeile aufruft (nur root). Synology dokumentiert diese
// Schnittstellen nicht für andere: antwortet DSM anders als erwartet, zeigt das Plugin nichts und
// ändert nichts.

var (
	errProxyChanged = errors.New("proxy_changed")
	errProxyTaken   = errors.New("proxy_taken")
	errProxyPort    = errors.New("proxy_port_in_use")
	errProxyHost    = errors.New("proxy_bad_host")
	errDSM          = errors.New("dsm_refused")
)

// webAPIProgram ist das Programm auf dem Gerät (im Test ein eigenes).
var webAPIProgram = "/usr/syno/bin/synowebapi"

// webAPI baut einen Aufruf. Werte sind JSON, also Text in Anführungszeichen.
func webAPI(api, method string, version int, params ...string) string {
	cmd := webAPIProgram + " --exec api=" + api + " method=" + method + " version=" + strconv.Itoa(version)
	for i := 0; i+1 < len(params); i += 2 {
		cmd += " " + params[i] + "=" + shQuote(params[i+1])
	}
	return cmd + " 2>/dev/null"
}

func jsonText(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return strings.TrimSpace(b.String())
}

// parseWebAPI sucht die Antwort in der Ausgabe: davor kann synowebapi die Anfrage wiederholen.
func parseWebAPI(out string) (data json.RawMessage, err error) {
	for i := 0; i < len(out); {
		j := strings.IndexByte(out[i:], '{')
		if j < 0 {
			break
		}
		i += j
		if i == 0 || out[i-1] == '\n' {
			var r struct {
				Success *bool
				Data    json.RawMessage
				Error   struct{ Code int }
			}
			if json.NewDecoder(strings.NewReader(out[i:])).Decode(&r) == nil && r.Success != nil {
				if *r.Success {
					return r.Data, nil
				}
				return nil, dsmError(r.Error.Code)
			}
		}
		i++
	}
	return nil, errDSM
}

func dsmError(code int) error {
	switch code {
	case 4152, 4156:
		return errProxyHost
	case 4154:
		return errProxyTaken
	case 4155:
		return errProxyPort
	case 4160:
		return errProxyChanged
	}
	return fmt.Errorf("%w (%d)", errDSM, code)
}

// --- Freigaben ---

// DSMShare ist eine Freigabe.
type DSMShare struct {
	Name       string `json:"name"`
	Volume     string `json:"volume,omitempty"`
	Desc       string `json:"desc,omitempty"`
	Encrypted  bool   `json:"encrypted,omitempty"`
	RecycleBin bool   `json:"recycleBin,omitempty"`
	QuotaMB    int64  `json:"quotaMB,omitempty"`
	UsedMB     int64  `json:"usedMB,omitempty"` // nennt DSM nicht überall
	Snapshots  bool   `json:"snapshots,omitempty"`
}

var sharesAPI = webAPI("SYNO.Core.Share", "list", 1, "additional", `["encryption","enable_share_cow","recyclebin","support_snapshot","share_quota"]`)

func parseShares(out string) ([]DSMShare, error) {
	data, err := parseWebAPI(out)
	if err != nil {
		return nil, err
	}
	var r struct {
		Shares []struct {
			Name     string  `json:"name"`
			VolPath  string  `json:"vol_path"`
			Desc     string  `json:"desc"`
			Enc      any     `json:"encryption"` // Zahl oder Wahrheitswert, je nach Fassung
			Recycle  bool    `json:"enable_recycle_bin"`
			Quota    float64 `json:"quota_value"`
			Used     float64 `json:"share_quota_used"`
			Snapshot bool    `json:"support_snapshot"`
		} `json:"shares"`
	}
	if json.Unmarshal(data, &r) != nil {
		return nil, errDSM
	}
	res := []DSMShare{}
	for _, x := range r.Shares {
		if x.Name == "" {
			continue
		}
		enc := false
		switch v := x.Enc.(type) {
		case float64:
			enc = v != 0
		case bool:
			enc = v
		}
		res = append(res, DSMShare{Name: x.Name, Volume: x.VolPath, Desc: x.Desc, Encrypted: enc, RecycleBin: x.Recycle, QuotaMB: int64(x.Quota), UsedMB: int64(x.Used), Snapshots: x.Snapshot})
	}
	slices.SortFunc(res, func(a, b DSMShare) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return res, nil
}

// validShare: Namen von Freigaben dürfen Leerzeichen und Umlaute tragen, aber keine Pfade sein.
func validShare(s string) bool {
	return s != "" && len(s) <= 128 && utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || strings.ContainsRune(`/\"*?<>|:`, r) })
}

// ShareSnapshot ist ein Snapshot einer Freigabe. Own: von diesem Plugin angelegt. Replica: die
// Replikation baut darauf auf. Gesperrte und solche löscht das Plugin nicht.
type ShareSnapshot struct {
	Time   string `json:"time"` // GMT+01-2026.12.12-14.03.05, zugleich die Kennung
	Desc   string `json:"desc,omitempty"`
	Locked bool   `json:"locked,omitempty"`
	Auto   bool   `json:"auto,omitempty"`
	Own    bool   `json:"own,omitempty"`

	Replica bool `json:"replica,omitempty"`
}

const snapOwner = "FerrumTix"

var validSnapTime = regexp.MustCompile(`^GMT[+-]\d{2}(:?\d{2})?-\d{4}\.\d{2}\.\d{2}-\d{2}\.\d{2}\.\d{2}$`)

func snapshotsAPI(share string) string {
	return webAPI("SYNO.Core.Share.Snapshot", "list", 2, "name", jsonText(share), "additional", `["desc","lock","schedule_snapshot"]`, "offset", "0", "limit", "-1")
}

func parseShareSnapshots(out string) ([]ShareSnapshot, error) {
	data, err := parseWebAPI(out)
	if err != nil {
		return nil, err
	}
	var r struct {
		Snapshots []struct {
			Time  string `json:"time"`
			Desc  string `json:"desc"`
			Lock  bool   `json:"lock"`
			Sched bool   `json:"schedule_snapshot"`
		} `json:"snapshots"`
	}
	if json.Unmarshal(data, &r) != nil {
		return nil, errDSM
	}
	res := []ShareSnapshot{}
	for _, x := range r.Snapshots {
		res = append(res, ShareSnapshot{Time: x.Time, Desc: x.Desc, Locked: x.Lock, Auto: x.Sched, Own: x.Desc == snapOwner || strings.HasPrefix(x.Desc, snapOwner+": ")})
	}
	// Die Zeit steht ab der ersten Jahreszahl im Namen; neueste zuerst.
	slices.SortFunc(res, func(a, b ShareSnapshot) int { return strings.Compare(snapKey(b.Time), snapKey(a.Time)) })
	return res, nil
}

func snapKey(s string) string {
	if i := strings.Index(s, "-2"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func (m *monitor) shareSnapshots(ctx context.Context, h Host, share string) ([]ShareSnapshot, error) {
	if !validShare(share) {
		return nil, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	out, err := s.root(ctx, snapshotsCommand(share))
	if err != nil {
		return nil, err
	}
	return parseSnapshotsAndPlans(share, out)
}

// --- Reverse Proxy ---

// ProxyRule ist eine Regel des Reverse Proxys, so weit das Plugin sie zeigt und ändert. Alles
// übrige einer Regel (Zugriffsprofil, eigene Kopfzeilen, Unbekanntes) bleibt beim Ändern stehen.
type ProxyRule struct {
	UUID      string   `json:"uuid,omitempty"`
	Etag      string   `json:"etag,omitempty"`
	Name      string   `json:"name"`
	FromHTTPS bool     `json:"fromHttps"`
	FromHost  string   `json:"fromHost"` // leer: jeder Name
	FromPort  int      `json:"fromPort"`
	HSTS      bool     `json:"hsts,omitempty"`
	ToHTTPS   bool     `json:"toHttps"`
	ToHost    string   `json:"toHost"`
	ToPort    int      `json:"toPort"`
	WebSocket bool     `json:"websocket"`
	Timeout   int      `json:"timeout"` // Sekunden ohne Antwort (Lesen und Senden)
	Headers   []string `json:"headers,omitempty"`
	Access    bool     `json:"access,omitempty"` // ein Zugriffsprofil begrenzt die Regel
}

const proxyAPI = "SYNO.Core.AppPortal.ReverseProxy"

var proxyListAPI = webAPI(proxyAPI, "list", 1)

type object = map[string]any

func sub(o object, k string) object {
	v, _ := o[k].(object)
	return v
}

func num(v any) int {
	n, _ := v.(json.Number)
	i, _ := strconv.Atoi(n.String())
	return i
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// proxyEntries liest die Regeln, wie DSM sie nennt. Zahlen bleiben, wie sie sind.
func proxyEntries(out string) ([]object, error) {
	data, err := parseWebAPI(out)
	if err != nil {
		return nil, err
	}
	var r struct {
		Entries []object `json:"entries"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&r) != nil {
		return nil, errDSM
	}
	return r.Entries, nil
}

// Die zwei Kopfzeilen, mit denen DSM Websockets durchreicht.
var socketHeaders = [][2]string{{"Upgrade", "$http_upgrade"}, {"Connection", "$connection_upgrade"}}

func isSocketHeader(name string) bool {
	return strings.EqualFold(name, "Upgrade") || strings.EqualFold(name, "Connection")
}

func proxyRule(e object) ProxyRule {
	from, to := sub(e, "frontend"), sub(e, "backend")
	r := ProxyRule{UUID: str(e["UUID"]), Etag: etagOf(jsonText(e)), Name: str(e["description"]),
		FromHTTPS: num(from["protocol"]) == 1, FromHost: str(from["fqdn"]), FromPort: num(from["port"]), HSTS: sub(from, "https")["hsts"] == true,
		ToHTTPS: num(to["protocol"]) == 1, ToHost: str(to["fqdn"]), ToPort: num(to["port"]), Timeout: num(e["proxy_read_timeout"]), Access: from["acl"] != nil}
	list, _ := e["customize_headers"].([]any)
	for _, x := range list {
		h, _ := x.(object)
		if n := str(h["name"]); strings.EqualFold(n, "Upgrade") {
			r.WebSocket = true
		} else if n != "" && !isSocketHeader(n) {
			r.Headers = append(r.Headers, n)
		}
	}
	return r
}

func parseProxy(out string) ([]ProxyRule, error) {
	list, err := proxyEntries(out)
	if err != nil {
		return nil, err
	}
	res := []ProxyRule{}
	for _, e := range list {
		res = append(res, proxyRule(e))
	}
	slices.SortFunc(res, func(a, b ProxyRule) int {
		return strings.Compare(strings.ToLower(a.Name+a.FromHost), strings.ToLower(b.Name+b.FromHost))
	})
	return res, nil
}

var (
	validFQDN  = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]{0,62})(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}))*$`)
	validRule  = regexp.MustCompile(`^[0-9a-fA-F-]{32,36}$`)
	defTimeout = 60
)

func (r *ProxyRule) valid() bool {
	if r == nil {
		return false
	}
	port := func(p int) bool { return p >= 1 && p <= 65535 }
	if r.Timeout == 0 {
		r.Timeout = defTimeout
	}
	return (r.UUID == "" || validRule.MatchString(r.UUID)) && utf8.ValidString(r.Name) && strings.TrimSpace(r.Name) != "" && len(r.Name) <= 200 && !strings.ContainsFunc(r.Name, func(c rune) bool { return c < ' ' }) &&
		(r.FromHost == "" || len(r.FromHost) <= 253 && validFQDN.MatchString(r.FromHost)) && len(r.ToHost) <= 253 && validFQDN.MatchString(r.ToHost) && !strings.HasPrefix(r.ToHost, "*") &&
		port(r.FromPort) && port(r.ToPort) && r.Timeout >= 1 && r.Timeout <= 86400
}

// proxyCommand baut den Befehl zum Anlegen oder Ändern. Beim Ändern muss die Regel noch so sein, wie
// der Browser sie gelesen hat; old ist ihr bisheriger Stand für die Ausgabe.
func proxyCommand(out string, r *ProxyRule) (cmd, old string, err error) {
	list, err := proxyEntries(out)
	if err != nil {
		return "", "", err
	}
	method, e := "create", object{"proxy_connect_timeout": defTimeout, "proxy_http_version": 1, "proxy_intercept_errors": false, "frontend": object{"acl": nil}, "backend": object{}}
	if r.UUID != "" {
		i := slices.IndexFunc(list, func(x object) bool { return str(x["UUID"]) == r.UUID })
		if i < 0 || proxyRule(list[i]).Etag != r.Etag {
			return "", "", errProxyChanged
		}
		method, e, old = "update", list[i], jsonText(list[i])
	}
	proto := map[bool]int{false: 0, true: 1}
	set := func(k string) object {
		o := sub(e, k)
		if o == nil {
			o = object{}
			e[k] = o
		}
		return o
	}
	e["description"] = strings.TrimSpace(r.Name)
	if r.UUID == "" || num(e["proxy_read_timeout"]) != r.Timeout {
		e["proxy_read_timeout"], e["proxy_send_timeout"] = r.Timeout, r.Timeout
	}
	from := set("frontend")
	from["fqdn"], from["port"], from["protocol"] = any(r.FromHost), r.FromPort, proto[r.FromHTTPS]
	if r.FromHost == "" {
		from["fqdn"] = nil // jeder Name
	}
	https := sub(from, "https")
	if https == nil {
		https = object{}
		from["https"] = https
	}
	https["hsts"] = r.HSTS && r.FromHTTPS
	to := set("backend")
	to["fqdn"], to["port"], to["protocol"] = r.ToHost, r.ToPort, proto[r.ToHTTPS]
	headers := []any{}
	have, _ := e["customize_headers"].([]any)
	had := false
	for _, x := range have {
		h, _ := x.(object)
		had = had || strings.EqualFold(str(h["name"]), "Upgrade")
	}
	for _, x := range have {
		if h, _ := x.(object); had == r.WebSocket || !isSocketHeader(str(h["name"])) {
			headers = append(headers, x)
		}
	}
	if r.WebSocket && !had {
		for _, h := range socketHeaders {
			headers = append(headers, object{"name": h[0], "value": h[1]})
		}
	}
	e["customize_headers"] = headers
	return webAPI(proxyAPI, method, 1, "entry", jsonText(e)), old, nil
}

// dsmAction führt die Aktionen an Snapshots und Reverse Proxy aus.
func (m *monitor) dsmAction(ctx context.Context, s *session, req actionRequest, r *actionRun) error {
	var cmd string
	switch req.Action {
	case "share.restore":
		line, stdin := sudoWrap(s.h, s.pw, pathPrefix+detached(restoreCommand(req.Name, req.Text, req.Folder, req.Paths)))
		err := run(ctx, s.c, line, stdin, r)
		switch out := r.output(); {
		case err == nil:
			return nil
		case sudoRefused(out):
			return errNoSudo
		case strings.Contains(out, "@@gone"):
			return errSnapGone
		case strings.Contains(out, "@@space"):
			return errNoSpace
		}
		return err
	case "share.snapshot":
		desc := snapOwner
		if t := strings.TrimSpace(req.Text); t != "" {
			desc += ": " + t
		}
		cmd = webAPI("SYNO.Core.Share.Snapshot", "create", 1, "name", jsonText(req.Name), "snapinfo", jsonText(map[string]any{"desc": desc, "lock": false}))
	case "share.delsnapshot":
		// Frisch gelesen: gelöscht wird nur, was noch da und inzwischen nicht gesperrt ist.
		out, err := s.root(ctx, snapshotsCommand(req.Name))
		if err != nil {
			return err
		}
		list, err := parseSnapshotsAndPlans(req.Name, out)
		if err != nil {
			return err
		}
		for _, t := range req.Paths {
			i := slices.IndexFunc(list, func(x ShareSnapshot) bool { return x.Time == t })
			if i < 0 {
				return errSnapGone
			}
			if list[i].Locked || list[i].Replica {
				return errSnapLocked
			}
		}
		cmd = webAPI("SYNO.Core.Share.Snapshot", "delete", 1, "name", jsonText(req.Name), "snapshots", jsonText(req.Paths))
	case "replica.sync":
		out, err := s.root(ctx, replicasAPI())
		if err != nil {
			return err
		}
		if cmd, err = replicaSync(out, req.Name); err != nil {
			return err
		}
	case "proxy.save", "proxy.delete":
		out, err := s.root(ctx, proxyListAPI)
		if err != nil {
			return err
		}
		if req.Action == "proxy.save" {
			var old string
			if cmd, old, err = proxyCommand(out, req.Proxy); err != nil {
				return err
			}
			if old != "" {
				fmt.Fprintln(r, "before:", old)
			}
			break
		}
		list, err := proxyEntries(out)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list, func(x object) bool { return str(x["UUID"]) == req.Proxy.UUID })
		if i < 0 || proxyRule(list[i]).Etag != req.Proxy.Etag {
			return errProxyChanged
		}
		fmt.Fprintln(r, "before:", jsonText(list[i]))
		cmd = webAPI(proxyAPI, "delete", 1, "uuids", jsonText([]string{req.Proxy.UUID}))
	}
	fmt.Fprintf(r, "$ %s\n", strings.TrimSuffix(cmd, " 2>/dev/null"))
	out, err := s.root(ctx, cmd)
	if err != nil {
		return err
	}
	fmt.Fprintln(r, strings.TrimSpace(out))
	_, err = parseWebAPI(out)
	return err
}

// validDSM prüft die Angaben, ehe eine Aktion beginnt.
func validDSM(req actionRequest) bool {
	switch req.Action {
	case "share.snapshot":
		return validShare(req.Name) && utf8.ValidString(req.Text) && len(req.Text) <= 200 && !strings.ContainsFunc(req.Text, func(r rune) bool { return r < ' ' })
	case "share.delsnapshot":
		return validShare(req.Name) && len(req.Paths) > 0 && len(req.Paths) <= maxSnapPaths && !slices.ContainsFunc(req.Paths, func(t string) bool { return !validSnapTime.MatchString(t) })
	case "replica.sync":
		return validPlan.MatchString(req.Name)
	case "share.restore":
		return validRestore(req)
	case "proxy.save":
		return req.Proxy.valid()
	case "proxy.delete":
		return req.Proxy != nil && validRule.MatchString(req.Proxy.UUID)
	}
	return false
}
