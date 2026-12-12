package main

import (
	"context"
	"regexp"
	"strings"
)

// Ein Dienst im Einzelnen: was systemctl status sagt und die letzten Zeilen seines Protokolls.

// UnitInfo ist die Antwort für die Oberfläche.
type UnitInfo struct {
	Status string `json:"status"`
	Log    string `json:"log"`
	// NoRoot: ohne root gelesen; das Protokoll kann dann unvollständig oder leer sein.
	NoRoot bool `json:"noRoot,omitempty"`
}

var validUnit = regexp.MustCompile(`^[A-Za-z0-9_@.:\\][A-Za-z0-9_@.:\\-]{0,240}\.(service|socket|timer|mount|automount|swap|path|target|device|scope|slice)$`)

// unitCommand: -n 0, damit im Status keine Zeilen stehen, die das Protokoll darunter ohnehin zeigt.
func unitCommand(unit string) string {
	q := shQuote(unit)
	return `echo "@@status"; systemctl status --no-pager --full -n 0 -- ` + q + ` 2>&1
echo "@@log"; if command -v journalctl >/dev/null 2>&1; then journalctl --no-pager -n 200 -o short-iso -u ` + q + ` 2>&1; else echo "journalctl: not found"; fi
true`
}

func (m *monitor) unitInfo(ctx context.Context, h Host, unit string) (UnitInfo, error) {
	if !validUnit.MatchString(unit) {
		return UnitInfo{}, errBadAction
	}
	ctx, cancel := context.WithTimeout(ctx, detailTimeout)
	defer cancel()
	s, err := m.open(ctx, h)
	if err != nil {
		return UnitInfo{}, err
	}
	defer s.Close()
	// Mit root, wo das geht: ein gewöhnlicher Benutzer sieht im Protokoll meist nur Eigenes.
	out, err := m.fileRun(ctx, s, h, unitCommand(unit))
	if err != nil {
		return UnitInfo{}, err
	}
	// Das Protokoll kann selbst Zeilen mit "@@" enthalten, deshalb nur an den zwei Marken teilen.
	status, log, _ := strings.Cut(out, "\n@@log\n")
	return UnitInfo{Status: strings.TrimSpace(strings.TrimPrefix(status, "@@status\n")), Log: strings.TrimSpace(log), NoRoot: !canRoot(h, m.get(h.ID))}, nil
}
