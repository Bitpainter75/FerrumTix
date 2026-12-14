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

// Tile ist eine Kachel der Übersicht (status-list, number, chart, facts). Mit PerDevice meldet das
// Plugin je Gerät eine eigene Kachel (Core.SetTile mit "<id>:<gerät>").
type Tile struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Label     Text   `json:"label"`
	PerDevice bool   `json:"perDevice,omitempty"`
}

// Facts sind die Daten einer Kachel der Art "facts": Zustand, eine Zeile darunter und Angaben.
type Facts struct {
	Title string    `json:"title"`
	State string    `json:"state"`
	Sub   Text      `json:"sub,omitempty"`
	Link  string    `json:"link,omitempty"`
	Rows  []FactRow `json:"rows"`
}

// FactRow ist eine Angabe; mit Pct zeichnet FerrumNix einen Balken, State färbt sie.
type FactRow struct {
	Label Text   `json:"label"`
	Value Text   `json:"value"`
	Pct   *int   `json:"pct,omitempty"`
	State string `json:"state,omitempty"`
}

// JobSpec ist ein wiederkehrender Auftrag.
type JobSpec struct {
	ID    string `json:"id"`
	Every string `json:"every"`
	// Live ist ein kürzerer Abstand (mindestens 20s), solange jemand die Kacheln ansieht.
	Live  string `json:"live,omitempty"`
	Label Text   `json:"label"`
}

// NotificationKind ist die Bezeichnung einer Art von Hinweisen und ihre Stufe: info (Vorgabe),
// success, warning oder failure.
type NotificationKind struct {
	Label Text   `json:"label"`
	Level string `json:"level,omitempty"`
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
	// NotificationKinds benennt die Arten für die Auswahl unter Einstellungen, Benachrichtigungen.
	NotificationKinds map[string]NotificationKind `json:"notificationKinds,omitempty"`
	MaxBody           int64                       `json:"maxBody,omitempty"`
	TimeoutSec        int                         `json:"timeoutSec,omitempty"`
	UI                *UI                         `json:"ui,omitempty"`
}
