// Package web serves the public wheel and the administration page on two
// separate ports.
package web

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"infnoise-wheel/internal/app"
	"infnoise-wheel/ui"
)

const (
	maxBody    = 1 << 20
	keepAlive  = 20 * time.Second // below the usual proxy timeout of 60 s
	maxStreams = 5000
)

// Server runs both sites.
type Server struct {
	ctx     context.Context
	app     *app.App
	auth    *auth
	streams atomic.Int64

	mu            sync.Mutex // guards the listeners and settings changes
	public, admin site
}

type site struct {
	addr string
	ln   net.Listener
	srv  *http.Server
}

// New prepares a server. Background work stops when ctx ends.
func New(ctx context.Context, a *app.App, dir string) (*Server, error) {
	x, err := newAuth(a, dir)
	if err != nil {
		return nil, err
	}
	return &Server{ctx: ctx, app: a, auth: x}, nil
}

func addresses(s app.Settings) (public, admin string) {
	return net.JoinHostPort(s.PublicAddr, strconv.Itoa(s.PublicPort)), net.JoinHostPort(s.AdminAddr, strconv.Itoa(s.AdminPort))
}

// Start opens both ports.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	public, admin := addresses(s.app.Settings())
	p, err := net.Listen("tcp", public)
	if err != nil {
		return fmt.Errorf("public port: %w", err)
	}
	a, err := net.Listen("tcp", admin)
	if err != nil {
		p.Close()
		return fmt.Errorf("administration port: %w", err)
	}
	s.public = serve(public, p, s.publicHandler())
	s.admin = serve(admin, a, s.adminHandler())
	return nil
}

func serve(addr string, ln net.Listener, h http.Handler) site {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			log.Printf("%s: %v", addr, err)
		}
	}()
	return site{addr, ln, srv}
}

// Close stops both sites.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range []site{s.public, s.admin} {
		if x.srv != nil {
			x.srv.Close()
		}
	}
}

// apply stores new settings and moves to new ports without a restart. When a
// port cannot be opened, nothing changes.
func (s *Server) apply(next app.Settings) error {
	next, err := next.Normalize()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	public, admin := addresses(next)
	type move struct {
		site    *site
		addr    string
		handler http.Handler
		ln      net.Listener
	}
	var moves []*move
	undo := func() {
		for _, m := range moves {
			if m.ln != nil {
				m.ln.Close()
			}
			// The old port was given up to change only its address: take it back.
			if m.site.ln == nil {
				ln, err := net.Listen("tcp", m.site.addr)
				if err != nil {
					log.Printf("reopening %s: %v", m.site.addr, err)
					continue
				}
				*m.site = serve(m.site.addr, ln, m.handler)
			}
		}
	}
	for _, m := range []*move{
		{site: &s.public, addr: public, handler: s.publicHandler()},
		{site: &s.admin, addr: admin, handler: s.adminHandler()},
	} {
		if m.addr == m.site.addr {
			continue
		}
		moves = append(moves, m)
		if m.ln, err = net.Listen("tcp", m.addr); err != nil {
			_, oldPort, _ := net.SplitHostPort(m.site.addr)
			_, newPort, _ := net.SplitHostPort(m.addr)
			if oldPort == newPort {
				m.site.ln.Close()
				m.site.ln = nil
				m.ln, err = net.Listen("tcp", m.addr)
			}
		}
		if err != nil {
			log.Printf("cannot open %s: %v", m.addr, err)
			undo()
			return app.Error("port_unavailable")
		}
	}
	if err := s.app.SetSettings(next); err != nil {
		undo()
		return err
	}
	for _, m := range moves {
		old := m.site.srv
		*m.site = serve(m.addr, m.ln, m.handler)
		log.Printf("now listening on %s", m.addr)
		// Leave time for the reply to this very request.
		time.AfterFunc(2*time.Second, func() { old.Close() })
	}
	return nil
}

func (s *Server) publicHandler() http.Handler {
	mux := http.NewServeMux()
	assets(mux, "public.html", "public.css", "public.js")
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { reply(w, s.app.Public()) })
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		s.stream(w, r, func() (any, bool) { return s.app.Public(), true })
	})
	return s.wrap(mux, func(c app.Settings) string { return c.PublicBase })
}

func (s *Server) adminHandler() http.Handler {
	mux := http.NewServeMux()
	assets(mux, "admin.html", "admin.css", "admin.js")

	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		x, ok := s.auth.session(r)
		reply(w, map[string]any{"setup": s.auth.needsSetup(), "signedIn": ok, "csrf": x.csrf, "language": s.app.Settings().Language})
	})
	signIn := func(check func(r *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ip, https := clientInfo(r, s.app.Settings().TrustedProxies)
			if !s.auth.allow(ip) {
				fail(w, app.Error("too_many_attempts"))
				return
			}
			if err := check(r); err != nil {
				fail(w, err)
				return
			}
			reply(w, map[string]string{"csrf": s.auth.login(w, ip, https).csrf})
		}
	}
	mux.HandleFunc("POST /api/setup", signIn(func(r *http.Request) error {
		var in struct{ Code, Password string }
		if err := decode(r, &in); err != nil {
			return err
		}
		return s.auth.completeSetup(in.Code, in.Password)
	}))
	mux.HandleFunc("POST /api/login", signIn(func(r *http.Request) error {
		var in struct{ Password string }
		if err := decode(r, &in); err != nil {
			return err
		}
		if len(in.Password) > maxPassword || !checkPassword(s.app.PasswordHash(), in.Password) {
			return app.Error("bad_password")
		}
		return nil
	}))

	read := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if _, ok := s.auth.session(r); !ok {
				fail(w, app.Error("signed_out"))
				return
			}
			h(w, r)
		})
	}
	write := func(pattern string, h func(r *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !s.auth.authorized(r) {
				fail(w, app.Error("signed_out"))
				return
			}
			if err := h(r); err != nil {
				fail(w, err)
				return
			}
			reply(w, map[string]bool{"ok": true})
		})
	}

	read("GET /api/state", func(w http.ResponseWriter, r *http.Request) { reply(w, s.app.Admin()) })
	read("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		s.stream(w, r, func() (any, bool) {
			_, ok := s.auth.session(r)
			return s.app.Admin(), ok
		})
	})
	read("GET /api/winners.csv", s.exportWinners)
	write("POST /api/names", func(r *http.Request) error {
		var in struct{ Names []string }
		if err := decode(r, &in); err != nil {
			return err
		}
		return s.app.SetNames(in.Names)
	})
	write("POST /api/spin", func(*http.Request) error { return s.app.Draw() })
	write("POST /api/winners/clear", func(*http.Request) error { return s.app.ClearWinners() })
	write("POST /api/nist", func(*http.Request) error { return s.app.StartNIST(s.ctx) })
	write("POST /api/settings", func(r *http.Request) error {
		// Start from the current values, so a partial update changes only its fields.
		next := s.app.Settings()
		next.TrustedProxies = nil
		current := s.app.Settings().TrustedProxies
		if err := decode(r, &next); err != nil {
			return err
		}
		if next.TrustedProxies == nil {
			next.TrustedProxies = current
		}
		return s.apply(next)
	})
	mux.HandleFunc("POST /api/password", func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.authorized(r) {
			fail(w, app.Error("signed_out"))
			return
		}
		signIn(func(r *http.Request) error {
			var in struct{ Current, Password string }
			if err := decode(r, &in); err != nil {
				return err
			}
			return s.auth.changePassword(in.Current, in.Password)
		})(w, r)
	})
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		s.auth.logout(w, r)
		reply(w, map[string]bool{"ok": true})
	})
	return s.wrap(mux, func(c app.Settings) string { return c.AdminBase })
}

func assets(mux *http.ServeMux, page string, names ...string) {
	file := func(name, kind string) http.HandlerFunc {
		body, err := fs.ReadFile(ui.Files, name)
		if err != nil {
			panic(err) // the files are part of the program
		}
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(body)
		}
	}
	mux.HandleFunc("GET /{$}", file(page, "text/html; charset=utf-8"))
	for _, n := range append(names, "i18n.js", "display.woff2", "icon.svg") {
		kind := map[string]string{
			"css": "text/css; charset=utf-8", "js": "text/javascript; charset=utf-8", "woff2": "font/woff2", "svg": "image/svg+xml",
		}[n[strings.LastIndex(n, ".")+1:]]
		mux.HandleFunc("GET /static/"+n, file("static/"+n, kind))
	}
}

// wrap adds the security headers and accepts requests whether or not the proxy
// has already removed the base path.
func (s *Server) wrap(next http.Handler, base func(app.Settings) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if b := base(s.app.Settings()); b != "" {
			if r.URL.Path == b {
				// Relative links need the final slash.
				h.Set("Location", b[strings.LastIndex(b, "/")+1:]+"/")
				w.WriteHeader(http.StatusTemporaryRedirect)
				return
			}
			if strings.HasPrefix(r.URL.Path, b+"/") {
				http.StripPrefix(b, next).ServeHTTP(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	var code app.Error
	status := http.StatusBadRequest
	if !errors.As(err, &code) {
		log.Printf("request failed: %v", err)
		code, status = "internal", http.StatusInternalServerError
	}
	switch code {
	case "signed_out", "bad_password", "bad_setup_code":
		status = http.StatusUnauthorized
	case "too_many_attempts":
		status = http.StatusTooManyRequests
	case app.ErrSpinning, app.ErrNISTActive, app.ErrNoKey, app.ErrNoNames, "port_unavailable":
		status = http.StatusConflict
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": string(code)})
}

// decode insists on a JSON content type, which other sites cannot send without
// permission.
func decode(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return app.Error("bad_request")
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBody)).Decode(v); err != nil {
		return app.Error("bad_request")
	}
	return nil
}

// stream sends the full view after every change, as Server-Sent Events.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, view func() (any, bool)) {
	if s.streams.Add(1) > maxStreams {
		s.streams.Add(-1)
		http.Error(w, "too many viewers", http.StatusServiceUnavailable)
		return
	}
	defer s.streams.Add(-1)
	changed, cancel := s.app.Subscribe()
	defer cancel()
	c := http.NewResponseController(w)
	c.SetReadDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // Nginx: do not hold events back
	ticker := time.NewTicker(keepAlive)
	defer ticker.Stop()
	for {
		v, ok := view()
		if !ok {
			return
		}
		body, err := json.Marshal(v)
		if err != nil {
			log.Printf("encoding state: %v", err)
			return
		}
		c.SetWriteDeadline(time.Now().Add(keepAlive))
		if _, err := fmt.Fprintf(w, "data: %s\n\n", body); err != nil || c.Flush() != nil {
			return
		}
		select {
		case <-changed:
		case <-ticker.C:
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Server) exportWinners(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="winners.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte("\xef\xbb\xbf")) // lets Excel recognise UTF-8
	out := csv.NewWriter(w)
	out.Write([]string{"round", "name", "time_utc", "source"})
	for _, x := range s.app.Winners() {
		name := x.Name
		if strings.ContainsAny(name[:1], "=+-@") {
			name = "'" + name // stop spreadsheets from running it as a formula
		}
		out.Write([]string{strconv.Itoa(x.Round), name, x.Time.Format(time.RFC3339), x.Source})
	}
	out.Flush()
}
