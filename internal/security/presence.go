package security

import (
	"encoding/base64"
	"sync"
	"time"
)

func base64RawURL(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

type Presence struct {
	mu       sync.Mutex
	tabs     map[string]time.Time
	grace    time.Duration
	emptyAt  time.Time
	fired    bool
	OnEmpty  func()
	OnActive func()
}

func NewPresence(grace time.Duration) *Presence {
	return &Presence{tabs: make(map[string]time.Time), grace: grace}
}

func (p *Presence) Heartbeat(tabID string) {
	if tabID == "" {
		return
	}
	p.mu.Lock()
	wasEmpty := p.fired
	p.tabs[tabID] = time.Now()
	p.fired = false
	p.emptyAt = time.Time{}
	p.mu.Unlock()
	if wasEmpty && p.OnActive != nil {
		p.OnActive()
	}
}

func (p *Presence) Disconnect(tabID string) {
	p.mu.Lock()
	delete(p.tabs, tabID)
	p.mu.Unlock()
}

func (p *Presence) Check(now time.Time) {
	p.mu.Lock()
	for id, last := range p.tabs {
		if now.Sub(last) > 90*time.Second {
			delete(p.tabs, id)
		}
	}
	if len(p.tabs) > 0 {
		p.emptyAt = time.Time{}
		p.fired = false
		p.mu.Unlock()
		return
	}
	if p.emptyAt.IsZero() {
		p.emptyAt = now
		p.mu.Unlock()
		return
	}
	if !p.fired && now.Sub(p.emptyAt) >= p.grace {
		p.fired = true
		p.mu.Unlock()
		if p.OnEmpty != nil {
			p.OnEmpty()
		}
		return
	}
	p.mu.Unlock()
}

func (p *Presence) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.tabs)
}

func (p *Presence) Empty() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.tabs) == 0
}

func (p *Presence) Snapshot() (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.tabs), p.fired
}
