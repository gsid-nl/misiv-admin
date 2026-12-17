// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package web serves the page of Misiv admin, logs people in, and passes what the page asks
// to the administration API of Misiv server and to LessorMQ, with keys that only this program
// knows.
package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gsid-nl/misiv-admin/internal/users"
)

// Options are what the page needs.
type Options struct {
	Users *users.Store
	// API is where the administration API is, and Key the key for it.
	API *url.URL
	Key string
	// LessorMQ is where LessorMQ is, or nil to leave it out, and LessorMQKey a key of the tenant
	// of Misiv server with the scope admin.
	LessorMQ    *url.URL
	LessorMQKey string
	// Page is the built page (web/dist); nil serves a note in its place.
	Page    fs.FS
	Version string
	Log     *slog.Logger
}

const (
	// cookie is the name of the session cookie. With __Host- the browser only takes it over
	// HTTPS, or from localhost, and only for this host.
	cookie = "__Host-misiv-admin"
	// idle is how long a session lasts without a request, and longest how long it lasts at all.
	idle    = 2 * time.Hour
	longest = 24 * time.Hour
	// tries is how many wrong logins one address may do in a quarter of an hour.
	tries       = 10
	triesPeriod = 15 * time.Minute
	// requestedBy is the header the page sends with what it changes: another site cannot.
	requestedBy = "X-Misiv-Admin"
)

type session struct {
	name          string
	started, last time.Time
	// stamp is the stamp of the user at the login; another password or a removal ends the session.
	stamp string
}

type server struct {
	Options
	proxy, lessorMQ *httputil.ReverseProxy

	mu       sync.Mutex
	sessions map[[32]byte]*session
	failures map[string][]time.Time
}

// New makes the handler of the page.
func New(o Options) http.Handler {
	s := &server{Options: o, sessions: map[[32]byte]*session{}, failures: map[string][]time.Time{}}
	s.proxy = proxy(o.API, o.Key, "/api", o.Log, "Misiv server does not answer: is its role admin running, and is MISIV_ADMIN_APP_API right?")
	if o.LessorMQ != nil {
		s.lessorMQ = proxy(o.LessorMQ, o.LessorMQKey, "/api/lessormq", o.Log, "LessorMQ does not answer: is it running, and is MISIV_ADMIN_APP_LESSORMQ_URL right?")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("/api/v1/", s.api)
	mux.HandleFunc("/api/lessormq/", s.lessor)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusNotFound, "there is nothing at "+r.Method+" "+r.URL.Path)
	})
	mux.HandleFunc("/", s.page)
	return headers(mux)
}

// proxy passes requests on to target, without the prefix of their path, with key and without
// the cookies of the browser.
func proxy(target *url.URL, key, prefix string, log *slog.Logger, down string) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = target.Scheme, target.Host
			r.Out.URL.Path = strings.TrimPrefix(r.In.URL.Path, prefix)
			r.Out.URL.RawPath = strings.TrimPrefix(r.In.URL.RawPath, prefix)
			r.Out.Host = target.Host
			r.Out.Header.Del("Cookie")
			r.Out.Header.Del(requestedBy)
			r.Out.Header.Set("Authorization", "Bearer "+key)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Error("no answer", "to", target.String(), "error", err)
			problem(w, http.StatusBadGateway, down)
		},
	}
}

// headers adds what every answer needs: the page loads nothing from elsewhere, and is never in
// a frame.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; "+
			"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func problem(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status), "message": text})
}

// ip gives the address of who asks. A web server in front of it on this machine says who that
// is.
func ip(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if addr := net.ParseIP(host); addr != nil && addr.IsLoopback() {
		if forwarded := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(forwarded) != nil {
			return forwarded
		}
	}
	return host
}

// tooOften tells whether an address tried too many wrong passwords lately.
func (s *server) tooOften(addr string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := s.failures[addr][:0]
	for _, at := range s.failures[addr] {
		if now.Sub(at) < triesPeriod {
			recent = append(recent, at)
		}
	}
	if len(recent) == 0 {
		delete(s.failures, addr)
	} else {
		s.failures[addr] = recent
	}
	return len(recent) >= tries
}

func (s *server) failed(addr string, now time.Time) {
	s.mu.Lock()
	s.failures[addr] = append(s.failures[addr], now)
	s.mu.Unlock()
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	addr := ip(r)
	if s.tooOften(addr, now) {
		s.Log.Warn("too many wrong logins", "ip", addr)
		problem(w, http.StatusTooManyRequests, "too many wrong passwords: try again in a quarter of an hour")
		return
	}
	var in struct{ Name, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		problem(w, http.StatusBadRequest, "send a name and a password")
		return
	}
	name, ok := s.Users.Check(strings.TrimSpace(in.Name), in.Password)
	if !ok {
		s.failed(addr, now)
		s.Log.Warn("a wrong login", "name", in.Name, "ip", addr)
		problem(w, http.StatusUnauthorized, "the name or the password is not right")
		return
	}
	token := rand.Text() + rand.Text()
	s.mu.Lock()
	s.sessions[sha256.Sum256([]byte(token))] = &session{name: name, started: now, last: now, stamp: s.Users.Stamp(name)}
	s.mu.Unlock()
	s.Log.Info("logged in", "name", name, "ip", addr)
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	s.tell(w, name)
}

// session gives who is logged in, or nil. Old sessions go away on the way.
func (s *server) session(r *http.Request) *session {
	c, err := r.Cookie(cookie)
	if err != nil {
		return nil
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, one := range s.sessions {
		if now.Sub(one.last) > idle || now.Sub(one.started) > longest {
			delete(s.sessions, key)
		}
	}
	key := sha256.Sum256([]byte(c.Value))
	one := s.sessions[key]
	if one == nil {
		return nil
	}
	if stamp := s.Users.Stamp(one.name); stamp == "" || stamp != one.stamp {
		delete(s.sessions, key)
		return nil
	}
	one.last = now
	return one
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, sha256.Sum256([]byte(c.Value)))
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	one := s.session(r)
	if one == nil {
		problem(w, http.StatusUnauthorized, "log in first")
		return
	}
	s.tell(w, one.name)
}

// tell says who is logged in, and what the page can show: the same after a login and later.
func (s *server) tell(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"name": name, "version": s.Version, "lessormq": s.lessorMQ != nil})
}

// allowed checks who asks, and that a change comes from the page. It logs every change.
func (s *server) allowed(w http.ResponseWriter, r *http.Request) bool {
	one := s.session(r)
	if one == nil {
		problem(w, http.StatusUnauthorized, "log in first")
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	if r.Header.Get(requestedBy) == "" {
		problem(w, http.StatusForbidden, "a change needs the header "+requestedBy)
		return false
	}
	s.Log.Info("change", "name", one.name, "method", r.Method, "path", r.URL.Path)
	return true
}

// api passes a request to the administration API.
func (s *server) api(w http.ResponseWriter, r *http.Request) {
	if s.allowed(w, r) {
		s.proxy.ServeHTTP(w, r)
	}
}

// lessorMQPaths are what the page may do in LessorMQ: look at the queues, their workers,
// history and messages, pause and resume a queue, and replay or delete failed messages. Not the
// keys or the tenant.
var lessorMQPaths = map[string]*regexp.Regexp{
	http.MethodGet:    regexp.MustCompile(`^/v1/(queues|history|tenant|messages/[^/]+|queues/[^/]+(/(workers|messages|history))?)$`),
	http.MethodPatch:  regexp.MustCompile(`^/v1/queues/[^/]+$`),
	http.MethodPost:   regexp.MustCompile(`^/v1/(messages/[^/]+/replay|queues/[^/]+/(replay|purge))$`),
	http.MethodDelete: regexp.MustCompile(`^/v1/messages/[^/]+$`),
}

// lessor passes a request to LessorMQ.
func (s *server) lessor(w http.ResponseWriter, r *http.Request) {
	if s.lessorMQ == nil {
		problem(w, http.StatusNotFound, "LessorMQ is not set up: see MISIV_ADMIN_APP_LESSORMQ_URL")
		return
	}
	if !s.allowed(w, r) {
		return
	}
	if re := lessorMQPaths[r.Method]; re == nil || !re.MatchString(strings.TrimPrefix(r.URL.EscapedPath(), "/api/lessormq")) {
		problem(w, http.StatusForbidden, "the page does not do "+r.Method+" "+r.URL.Path+" in LessorMQ")
		return
	}
	s.lessorMQ.ServeHTTP(w, r)
}

// page serves the files of the page, and index.html for every path the page knows itself.
func (s *server) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		problem(w, http.StatusMethodNotAllowed, "the page is only read")
		return
	}
	if s.Page == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("This misiv-admin was built without its page: run make web first.\n"))
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if info, err := fs.Stat(s.Page, name); err != nil || info.IsDir() {
		name = "index.html"
	}
	if strings.HasPrefix(name, "assets/") {
		// Their names have a hash of what is in them.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	data, err := fs.ReadFile(s.Page, name)
	if errors.Is(err, fs.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		problem(w, http.StatusInternalServerError, err.Error())
		return
	}
	http.ServeContent(w, r, name, time.Time{}, strings.NewReader(string(data)))
}
