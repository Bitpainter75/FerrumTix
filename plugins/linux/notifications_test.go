package main

import "testing"

// Jede Art von Hinweisen hat eine Bezeichnung, sonst stünde in der Auswahl der Satz mit Lücken.
func TestEveryNotificationHasALabel(t *testing.T) {
	m := manifest()
	for k := range m.Notifications {
		if n := m.NotificationKinds[k]; n.Label["en"] == "" || n.Label["de"] == "" || n.Level == "" {
			t.Errorf("notification %q has no label or level", k)
		}
	}
	if len(m.NotificationKinds) != len(m.Notifications) {
		t.Errorf("%d labels for %d notifications", len(m.NotificationKinds), len(m.Notifications))
	}
}
