package ferrumnix

// Text ist ein Text je Sprache (en, de, ...).
type Text map[string]string

// Secret ist ein Zugang, den das Plugin braucht (text, password, token, ssh-key).
type Secret struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Label Text   `json:"label"`
}

// Permissions sind die Rechte, denen der Administrator beim Koppeln zustimmt.
type Permissions struct {
	Secrets  []Secret `json:"secrets,omitempty"`
	Notify   bool     `json:"notify,omitempty"`
	Outbound []string `json:"outbound,omitempty"`
}

// NavEntry ist ein Eintrag in der Navigation.
type NavEntry struct {
	Path  string `json:"path"`
	Label Text   `json:"label"`
	Icon  string `json:"icon,omitempty"`
}

// Tile ist eine Kachel der Übersicht (status-list, number, chart).
type Tile struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label Text   `json:"label"`
}

// JobSpec ist ein wiederkehrender Auftrag.
type JobSpec struct {
	ID    string `json:"id"`
	Every string `json:"every"`
	Label Text   `json:"label"`
}

// UI beschreibt die Oberfläche; Module und SHA256 setzt das SDK.
type UI struct {
	Module  string `json:"module"`
	SHA256  string `json:"sha256"`
	Element string `json:"element"`
}

// Manifest beschreibt das Plugin (docs/plugin-api.md, Manifest).
type Manifest struct {
	API           int             `json:"api"`
	ID            string          `json:"id"`
	Version       string          `json:"version"`
	MinCore       string          `json:"minCore,omitempty"`
	Name          Text            `json:"name"`
	Icon          string          `json:"icon,omitempty"`
	AdminOnly     bool            `json:"adminOnly"`
	Networks      string          `json:"networks,omitempty"`
	Permissions   Permissions     `json:"permissions"`
	Nav           []NavEntry      `json:"nav,omitempty"`
	Tiles         []Tile          `json:"tiles,omitempty"`
	Jobs          []JobSpec       `json:"jobs,omitempty"`
	Notifications map[string]Text `json:"notifications,omitempty"`
	MaxBody       int64           `json:"maxBody,omitempty"`
	TimeoutSec    int             `json:"timeoutSec,omitempty"`
	UI            *UI             `json:"ui,omitempty"`
}
