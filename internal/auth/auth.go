// Package auth provides session-cookie authentication with CSRF protection.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	// SessionCookie is the session cookie name.
	SessionCookie = "talosui_session"
	// CSRFHeader must carry the session's CSRF token on mutating requests.
	CSRFHeader = "X-CSRF-Token"

	sessionTTL      = 12 * time.Hour
	maxLoginPerMin  = 10
	loginWindowSize = time.Minute
)

// ErrUnauthorized is returned for missing/invalid sessions.
var ErrUnauthorized = errors.New("unauthorized")

type session struct {
	expires time.Time
	csrf    string
}

// Manager validates passwords and tracks sessions in memory.
type Manager struct {
	hash    []byte // bcrypt hash; nil means auth disabled
	secure  bool   // set Secure on cookies
	mu      sync.Mutex
	session map[string]*session
	// naive per-IP login rate limiting
	attempts map[string][]time.Time
}

// NewFromEnv builds a Manager from TALOS_UI_PASSWORD_HASH (bcrypt) or
// TALOS_UI_PASSWORD (hashed at startup). With neither set, auth is disabled.
func NewFromEnv(log *slog.Logger) (*Manager, error) {
	m := &Manager{session: map[string]*session{}, attempts: map[string][]time.Time{}}
	if h := os.Getenv("TALOS_UI_PASSWORD_HASH"); h != "" {
		if _, err := bcrypt.Cost([]byte(h)); err != nil {
			return nil, errors.New("TALOS_UI_PASSWORD_HASH is not a valid bcrypt hash")
		}
		m.hash = []byte(h)
		return m, nil
	}
	if p := os.Getenv("TALOS_UI_PASSWORD"); p != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		m.hash = h
		return m, nil
	}
	log.Warn("authentication is DISABLED: set TALOS_UI_PASSWORD or TALOS_UI_PASSWORD_HASH to require login")
	return m, nil
}

// Enabled reports whether login is required.
func (m *Manager) Enabled() bool { return m.hash != nil }

func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return hex.EncodeToString(b)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimited records an attempt for ip and reports whether it exceeds the cap.
func (m *Manager) rateLimited(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-loginWindowSize)
	kept := m.attempts[ip][:0]
	for _, t := range m.attempts[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	m.attempts[ip] = kept
	return len(kept) > maxLoginPerMin
}

// Login validates the password and creates a session. It returns the session
// token and CSRF token.
func (m *Manager) Login(r *http.Request, password string) (sessionToken, csrfToken string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.Enabled() {
		return "", "", errors.New("authentication is disabled")
	}
	if m.rateLimited(clientIP(r)) {
		return "", "", errors.New("too many login attempts; try again later")
	}
	if bcrypt.CompareHashAndPassword(m.hash, []byte(password)) != nil {
		return "", "", errors.New("invalid password")
	}
	st, ct := token(), token()
	m.session[st] = &session{expires: time.Now().Add(sessionTTL), csrf: ct}
	return st, ct, nil
}

// Logout removes the session for the request, if any.
func (m *Manager) Logout(r *http.Request) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.session, c.Value)
}

// Check validates the request's session (and CSRF token for mutating
// methods). Returns nil when authorized.
func (m *Manager) Check(r *http.Request) error {
	if !m.Enabled() {
		return nil
	}
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return ErrUnauthorized
	}
	m.mu.Lock()
	s, ok := m.session[c.Value]
	if ok && time.Now().After(s.expires) {
		delete(m.session, c.Value)
		ok = false
	}
	m.mu.Unlock()
	if !ok {
		return ErrUnauthorized
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if r.Header.Get(CSRFHeader) != s.csrf {
		return errors.New("missing or invalid CSRF token")
	}
	return nil
}

// CSRFToken returns the CSRF token for the request's session ("" if none).
func (m *Manager) CSRFToken(r *http.Request) string {
	if !m.Enabled() {
		return ""
	}
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.session[c.Value]; ok && time.Now().Before(s.expires) {
		return s.csrf
	}
	return ""
}

// SetSessionCookie writes the session cookie on a response.
func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.secure,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

// ClearSessionCookie expires the session cookie.
func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: m.secure, MaxAge: -1,
	})
}
