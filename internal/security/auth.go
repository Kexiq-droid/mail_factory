package security

import (
	"crypto/subtle"
	"errors"
	"sync"
	"time"
)

const (
	SessionCookieName = "mp_session"
	SessionTTL        = 12 * time.Hour
	LaunchTTL         = 10 * time.Minute
)

type Session struct {
	ID        string
	CSRF      string
	CreatedAt time.Time
	LastSeen  time.Time
}

type Auth struct {
	mu          sync.Mutex
	launchToken string
	launchAt    time.Time
	launchUsed  bool
	sessions    map[string]*Session
}

func NewAuth() (*Auth, error) {
	token, err := RandomToken(32)
	if err != nil {
		return nil, err
	}
	return &Auth{
		launchToken: token,
		launchAt:    time.Now(),
		sessions:    make(map[string]*Session),
	}, nil
}

func (a *Auth) LaunchToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.launchToken
}

func (a *Auth) LaunchExpired() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.launchUsed || time.Since(a.launchAt) > LaunchTTL
}

// ConsumeLaunch validates and permanently invalidates the one-time token.
func (a *Auth) ConsumeLaunch(token string) (*Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.launchUsed || time.Since(a.launchAt) > LaunchTTL {
		return nil, errors.New("launch link has expired or was already used")
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(a.launchToken)) != 1 {
		return nil, errors.New("invalid launch token")
	}
	a.launchUsed = true
	id, err := RandomToken(32)
	if err != nil {
		return nil, err
	}
	csrf, err := RandomToken(32)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	s := &Session{ID: id, CSRF: csrf, CreatedAt: now, LastSeen: now}
	a.sessions[id] = s
	return s, nil
}

func (a *Auth) Get(sessionID string) (*Session, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[sessionID]
	if !ok {
		return nil, false
	}
	if time.Since(s.LastSeen) > SessionTTL {
		delete(a.sessions, sessionID)
		return nil, false
	}
	s.LastSeen = time.Now()
	copy := *s
	return &copy, true
}

func (a *Auth) CSRFValid(sessionID, token string) bool {
	s, ok := a.Get(sessionID)
	if !ok || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.CSRF), []byte(token)) == 1
}

func (a *Auth) SessionCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.sessions)
}

func (a *Auth) Cleanup() {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for id, s := range a.sessions {
		if now.Sub(s.LastSeen) > SessionTTL {
			delete(a.sessions, id)
		}
	}
}

func RandomToken(n int) (string, error) {
	b, err := randomBytes(n)
	if err != nil {
		return "", err
	}
	return base64RawURL(b), nil
}
