package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infnoise-wheel/internal/app"
	"infnoise-wheel/internal/trng"
)

type noKey struct{}

func (noKey) Read([]byte) (int, error) { return 0, trng.ErrUnavailable }
func (noKey) Status() trng.Status      { return trng.Status{State: trng.StateMissing} }
func (noKey) Select(trng.Key)          {}
func (noKey) Capture(context.Context, int, func(int, int)) ([]byte, trng.Key, error) {
	return nil, trng.Key{}, trng.ErrUnavailable
}

type env struct {
	t      *testing.T
	srv    *Server
	app    *app.App
	dir    string
	client *http.Client
	csrf   string
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func newEnv(t *testing.T) *env {
	dir := t.TempDir()
	a, err := app.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.SetSource(noKey{})
	s := a.Settings()
	s.PublicPort, s.AdminPort = freePort(t), freePort(t)
	if err := a.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	srv, err := New(t.Context(), a, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &env{t: t, srv: srv, app: a, dir: dir, client: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (e *env) url(admin bool, path string) string {
	s := e.app.Settings()
	port := s.PublicPort
	if admin {
		port = s.AdminPort
	}
	return fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
}

func (e *env) post(path, body string) (int, map[string]any) {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.url(true, path), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", e.csrf)
	res, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) get(url string) int {
	e.t.Helper()
	res, err := e.client.Get(url)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func (e *env) signIn() {
	e.t.Helper()
	code, err := os.ReadFile(filepath.Join(e.dir, setupCodeFile))
	if err != nil {
		e.t.Fatal(err)
	}
	status, out := e.post("/api/setup", fmt.Sprintf(`{"code":%q,"password":"correct horse"}`, strings.TrimSpace(string(code))))
	if status != 200 {
		e.t.Fatal(status, out)
	}
	e.csrf = out["csrf"].(string)
}

func TestSetupNeedsTheCodeAndWorksOnce(t *testing.T) {
	e := newEnv(t)
	if status, out := e.post("/api/setup", `{"code":"WRONG","password":"correct horse"}`); status != 401 {
		t.Error(status, out)
	}
	e.signIn()
	if _, err := os.Stat(filepath.Join(e.dir, setupCodeFile)); err == nil {
		t.Error("the used setup code is still on disk")
	}
	if status, _ := e.post("/api/setup", `{"code":"","password":"another password"}`); status != 401 {
		t.Error("setup ran twice:", status)
	}
}

func TestAdminNeedsSessionAndToken(t *testing.T) {
	e := newEnv(t)
	if got := e.get(e.url(true, "/api/state")); got != 401 {
		t.Error("state without a session:", got)
	}
	e.signIn()
	if got := e.get(e.url(true, "/api/state")); got != 200 {
		t.Error("state with a session:", got)
	}
	token := e.csrf
	e.csrf = "forged"
	if status, _ := e.post("/api/names", `{"names":["x"]}`); status != 401 {
		t.Error("forged token accepted:", status)
	}
	e.csrf = token
	if status, out := e.post("/api/names", `{"names":["Ana","Bob"]}`); status != 200 {
		t.Error(status, out)
	}
	if status, out := e.post("/api/spin", `{}`); status != 200 {
		t.Error(status, out)
	}
}

func TestPublicPortExposesNothingElse(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/", "/static/public.js", "/api/state"} {
		if got := e.get(e.url(false, p)); got != 200 {
			t.Errorf("%s: %d", p, got)
		}
	}
	for _, p := range []string{"/api/session", "/api/winners.csv", "/static/admin.js", "/admin", "/admin.html", "/../state.json"} {
		if got := e.get(e.url(false, p)); got != 404 {
			t.Errorf("%s: %d, want 404", p, got)
		}
	}
	for _, p := range []string{"/api/spin", "/api/names", "/api/login", "/api/settings", "/api/setup"} {
		res, err := http.Post(e.url(false, p), "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Errorf("POST %s: %d, want 404", p, res.StatusCode)
		}
	}
	res, err := http.Get(e.url(false, "/api/state"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var state map[string]any
	json.NewDecoder(res.Body).Decode(&state)
	for _, secret := range []string{"settings", "status", "passwordHash"} {
		if _, ok := state[secret]; ok {
			t.Errorf("the public state contains %q", secret)
		}
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	for range attemptsAllowed {
		if status, _ := e.post("/api/login", `{"password":"wrong password"}`); status != 401 {
			t.Fatal(status)
		}
	}
	if status, _ := e.post("/api/login", `{"password":"correct horse"}`); status != 429 {
		t.Error("no limit:", status)
	}
}

func TestPortsMoveWithoutRestart(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	before := e.app.Settings()
	if status, out := e.post("/api/settings", fmt.Sprintf(`{"publicPort":%d}`, busy.Addr().(*net.TCPAddr).Port)); status != 409 {
		t.Error("busy port:", status, out)
	}
	if e.app.Settings().PublicPort != before.PublicPort || e.get(e.url(false, "/")) != 200 {
		t.Error("a failed move changed something")
	}
	if status, out := e.post("/api/settings", fmt.Sprintf(`{"publicPort":%d,"adminPort":%d}`, freePort(t), freePort(t))); status != 200 {
		t.Fatal(status, out)
	}
	if e.app.Settings().PublicPort == before.PublicPort || e.get(e.url(false, "/")) != 200 || e.get(e.url(true, "/")) != 200 {
		t.Error("the new ports do not answer")
	}
	// Same port, wider address.
	if status, out := e.post("/api/settings", `{"publicAddr":"0.0.0.0"}`); status != 200 || e.get(e.url(false, "/")) != 200 {
		t.Error(status, out)
	}
	if len(e.app.Settings().TrustedProxies) != 2 {
		t.Error("a partial update dropped the trusted proxies")
	}
}

func TestBasePathWorksStrippedOrNot(t *testing.T) {
	e := newEnv(t)
	s := e.app.Settings()
	s.PublicBase = "/games/wheel"
	if err := e.app.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/", "/games/wheel", "/games/wheel/", "/games/wheel/api/state", "/static/public.js"} {
		if got := e.get(e.url(false, p)); got != 200 {
			t.Errorf("%s: %d", p, got)
		}
	}
	if got := e.get(e.url(false, "/games/wheelbarrow")); got != 404 {
		t.Error("prefix matched part of a word:", got)
	}
}

func TestForwardedHeadersNeedATrustedProxy(t *testing.T) {
	for _, c := range []struct {
		remote, forwarded, wantIP string
		wantHTTPS                 bool
	}{
		{"127.0.0.1:5", "203.0.113.9", "203.0.113.9", true},
		{"127.0.0.1:5", "6.6.6.6, 203.0.113.9", "203.0.113.9", true}, // the first hop is forged
		{"127.0.0.1:5", "203.0.113.9:4433", "203.0.113.9", true},
		{"198.51.100.7:5", "203.0.113.9", "198.51.100.7", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("X-Forwarded-For", c.forwarded)
		r.Header.Set("X-Forwarded-Proto", "https")
		ip, https := clientInfo(r, []string{"127.0.0.0/8"})
		if ip != c.wantIP || https != c.wantHTTPS {
			t.Errorf("%+v: got %s %v", c, ip, https)
		}
	}
}

func TestEventsArriveLive(t *testing.T) {
	e := newEnv(t)
	res, err := http.Get(e.url(false, "/api/events"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewScanner(res.Body)
	lines.Scan()
	if err := e.app.SetNames([]string{"Zoé"}); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		if strings.Contains(lines.Text(), "Zoé") {
			return
		}
	}
	t.Error("the change never arrived")
}

func TestPasswordReset(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	if err := RequestPasswordReset(e.dir); err != nil {
		t.Fatal(err)
	}
	x, err := newAuth(e.app, e.dir)
	if err != nil || !x.needsSetup() || e.app.PasswordHash() != "" {
		t.Error("the password survived a reset", err)
	}
}
