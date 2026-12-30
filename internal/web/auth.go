package web

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"infnoise-wheel/internal/app"
)

const (
	cookieName       = "wheel_admin"
	sessionLife      = 12 * time.Hour
	hashIterations   = 210_000
	minPassword      = 10
	maxPassword      = 200
	attemptsAllowed  = 5
	attemptsWindow   = 5 * time.Minute
	attemptsTotal    = 50 // across all addresses, against distributed guessing
	setupCodeFile    = "setup-code.txt"
	resetRequestFile = "reset-password"
)

type session struct {
	csrf    string
	expires time.Time
}

type auth struct {
	app *app.App
	dir string

	mu       sync.Mutex
	setup    string // one-time code, empty once a password exists
	sessions map[[32]byte]session
	attempts map[string][]time.Time
}

func newAuth(a *app.App, dir string) (*auth, error) {
	x := &auth{app: a, dir: dir, sessions: map[[32]byte]session{}, attempts: map[string][]time.Time{}}
	reset := filepath.Join(dir, resetRequestFile)
	if _, err := os.Stat(reset); err == nil {
		if err := a.SetPasswordHash(""); err != nil {
			return nil, err
		}
		if err := os.Remove(reset); err != nil {
			return nil, err
		}
	}
	if a.PasswordHash() == "" {
		x.setup = rand.Text()[:12]
		file := filepath.Join(dir, setupCodeFile)
		if err := os.WriteFile(file, []byte(x.setup+"\r\n"), 0o600); err != nil {
			return nil, err
		}
		log.Printf("no administrator password yet: the setup code is in %s", file)
	}
	return x, nil
}

// RequestPasswordReset asks the next start to forget the password.
func RequestPasswordReset(dir string) error {
	return os.WriteFile(filepath.Join(dir, resetRequestFile), nil, 0o600)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha512.New, password, salt, hashIterations, 32)
	if err != nil {
		return "", err
	}
	e := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha512$%d$%s$%s", hashIterations, e.EncodeToString(salt), e.EncodeToString(key)), nil
}

func checkPassword(stored, password string) bool {
	parts := strings.Split(stored, "$")
	var iterations int
	if len(parts) != 4 || parts[0] != "pbkdf2-sha512" {
		return false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &iterations); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha512.New, password, salt, iterations, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// allow counts an attempt before it is checked, so parallel guesses count too.
func (x *auth) allow(client string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	now := time.Now()
	total := 0
	for c, times := range x.attempts {
		for len(times) > 0 && now.Sub(times[0]) > attemptsWindow {
			times = times[1:]
		}
		if len(times) == 0 {
			delete(x.attempts, c)
			continue
		}
		x.attempts[c] = times
		total += len(times)
	}
	if len(x.attempts[client]) >= attemptsAllowed || total >= attemptsTotal {
		return false
	}
	x.attempts[client] = append(x.attempts[client], now)
	return true
}

func (x *auth) needsSetup() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.setup != ""
}

func validPassword(p string) error {
	if utf8.RuneCountInString(p) < minPassword || len(p) > maxPassword {
		return app.Error("weak_password")
	}
	return nil
}

func (x *auth) completeSetup(code, password string) error {
	if err := validPassword(password); err != nil {
		return err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	code = strings.ToUpper(strings.TrimSpace(code))
	if x.setup == "" || subtle.ConstantTimeCompare([]byte(code), []byte(x.setup)) != 1 {
		return app.Error("bad_setup_code")
	}
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	if err := x.app.SetPasswordHash(h); err != nil {
		return err
	}
	x.setup = ""
	if err := os.Remove(filepath.Join(x.dir, setupCodeFile)); err != nil {
		log.Printf("removing the used setup code: %v", err)
	}
	return nil
}

// changePassword also signs out every other session.
func (x *auth) changePassword(current, next string) error {
	if !checkPassword(x.app.PasswordHash(), current) {
		return app.Error("bad_password")
	}
	if err := validPassword(next); err != nil {
		return err
	}
	h, err := hashPassword(next)
	if err != nil {
		return err
	}
	if err := x.app.SetPasswordHash(h); err != nil {
		return err
	}
	x.mu.Lock()
	clear(x.sessions)
	x.mu.Unlock()
	return nil
}

func (x *auth) login(w http.ResponseWriter, client string, secure bool) session {
	token := rand.Text()
	s := session{csrf: rand.Text(), expires: time.Now().Add(sessionLife)}
	x.mu.Lock()
	for k, old := range x.sessions {
		if time.Now().After(old.expires) {
			delete(x.sessions, k)
		}
	}
	x.sessions[sha256.Sum256([]byte(token))] = s
	delete(x.attempts, client)
	x.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionLife.Seconds()),
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	})
	return s
}

func (x *auth) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		x.mu.Lock()
		delete(x.sessions, sha256.Sum256([]byte(c.Value)))
		x.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (x *auth) session(r *http.Request) (session, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return session{}, false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	s, ok := x.sessions[sha256.Sum256([]byte(c.Value))]
	return s, ok && time.Now().Before(s.expires)
}

// authorized checks the session and the anti-forgery token of a change.
func (x *auth) authorized(r *http.Request) bool {
	s, ok := x.session(r)
	return ok && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(s.csrf)) == 1
}

// clientInfo returns the visitor's address and whether they used HTTPS. The
// X-Forwarded headers count only when a trusted proxy sent them.
func clientInfo(r *http.Request, trusted []string) (ip string, https bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	https = r.TLS != nil
	isTrusted := func(s string) bool {
		addr, err := netip.ParseAddr(s)
		if err != nil {
			return false
		}
		for _, p := range trusted {
			if prefix, err := netip.ParsePrefix(p); err == nil && prefix.Contains(addr.Unmap()) {
				return true
			}
		}
		return false
	}
	if !isTrusted(host) {
		return host, https
	}
	https = https || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if h, _, err := net.SplitHostPort(hop); err == nil { // IIS adds the port
			hop = h
		}
		if _, err := netip.ParseAddr(hop); err != nil {
			break
		}
		host = hop
		if !isTrusted(hop) {
			break
		}
	}
	return host, https
}
