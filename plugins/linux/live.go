package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Solange jemand die Übersicht oder die Seiten des Plugins offen hat, fragt das Plugin die Geräte
// alle 30 statt 60 Sekunden ab. Damit das keine zusätzlichen Anmeldungen kostet (jede steht im
// Protokoll des Geräts), bleibt die Verbindung dazwischen offen.

const (
	liveEvery = 28 * time.Second // Abstand beim Zusehen, etwas unter dem Takt der Oberfläche
	liveFor   = 45 * time.Second // so lange nach dem letzten Blick gilt noch jemand als Zuschauer
)

func (m *monitor) live() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.now().Before(m.liveUntil)
}

// watch meldet, dass jemand zusieht, und frischt die genannten Geräte im Hintergrund auf, wenn ihr
// Stand älter ist als liveEvery.
func (m *monitor) watch(hosts []Host) {
	m.mu.Lock()
	m.liveUntil = m.now().Add(liveFor)
	m.mu.Unlock()
	for _, h := range hosts {
		if !h.Disabled {
			go m.checkDue(context.Background(), h)
		}
	}
}

// checkDue fragt ein Gerät ab und meldet seine Kachel, wenn der Stand alt genug ist und nicht
// gerade schon jemand fragt: Kern und offene Seiten stoßen beide an.
func (m *monitor) checkDue(ctx context.Context, h Host) {
	m.mu.Lock()
	if m.checking[h.ID] || m.now().Sub(m.status[h.ID].Checked) < liveEvery-5*time.Second {
		m.mu.Unlock()
		return
	}
	m.checking[h.ID] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.checking, h.ID)
		m.mu.Unlock()
	}()
	m.check(ctx, h, false)
	if err := m.publishTile(ctx, h); err != nil {
		m.log.Warn("tile not delivered", "host", h.ID, "error", err)
	}
}

// connPool hält je Gerät höchstens eine freie Verbindung.
type connPool struct {
	mu   sync.Mutex
	idle map[string]*idleConn
}

type idleConn struct {
	c     *ssh.Client
	pw    string
	key   string
	timer *time.Timer
}

func connKey(h Host) string {
	return fmt.Sprintf("%s|%d|%s|%s|%s", h.Address, h.Port, h.User, h.Auth, h.HostKey)
}

// take gibt die freie Verbindung, wenn sie zu den Angaben des Geräts passt und noch lebt.
func (p *connPool) take(h Host) (*ssh.Client, string) {
	p.mu.Lock()
	i := p.idle[h.ID]
	delete(p.idle, h.ID)
	p.mu.Unlock()
	if i == nil || !i.timer.Stop() {
		return nil, ""
	}
	if i.key == connKey(h) && alive(i.c) {
		return i.c, i.pw
	}
	i.c.Close()
	return nil, ""
}

// alive fragt nach einem Lebenszeichen; eine tote Leitung antwortet nicht.
func alive(c *ssh.Client) bool {
	ok := make(chan bool, 1)
	go func() {
		_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
		ok <- err == nil
	}()
	select {
	case v := <-ok:
		return v
	case <-time.After(3 * time.Second):
		return false
	}
}

func (p *connPool) put(h Host, c *ssh.Client, pw string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idle[h.ID] != nil {
		return false
	}
	if p.idle == nil {
		p.idle = map[string]*idleConn{}
	}
	i := &idleConn{c: c, pw: pw, key: connKey(h)}
	i.timer = time.AfterFunc(liveFor, func() {
		p.mu.Lock()
		if p.idle[h.ID] == i {
			delete(p.idle, h.ID)
		}
		p.mu.Unlock()
		c.Close()
	})
	p.idle[h.ID] = i
	return true
}

// drop schließt die freie Verbindung eines Geräts (geänderte Angaben, entfernt).
func (p *connPool) drop(id string) {
	p.mu.Lock()
	i := p.idle[id]
	delete(p.idle, id)
	p.mu.Unlock()
	if i != nil && i.timer.Stop() {
		i.c.Close()
	}
}
