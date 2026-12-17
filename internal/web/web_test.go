// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gsid-nl/misiv-admin/internal/users"
)

type fixture struct {
	t      *testing.T
	url    string
	client *http.Client
	// users is the file with the people who may log in.
	users string
	// asked are the requests the administration API got.
	asked []*http.Request
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"path": "`+r.URL.Path+`"}`)
	}))
	t.Cleanup(api.Close)
	f.users = filepath.Join(t.TempDir(), "users.json")
	people, err := users.Open(f.users)
	if err != nil {
		t.Fatal(err)
	}
	if err := people.Add("guido", "a long password"); err != nil {
		t.Fatal(err)
	}
	apiURL, _ := url.Parse(api.URL)
	page := fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>the page")}, "assets/app-1234.js": {Data: []byte("app()")}}
	// httptest serves on 127.0.0.1, where a browser takes a __Host- cookie without HTTPS. The
	// jar of Go does not, so the test uses TLS.
	server := httptest.NewTLSServer(New(Options{Users: people, API: apiURL, Key: "the-key", Page: page, Version: "1.0", Log: slog.New(slog.NewTextHandler(t.Output(), nil))}))
	t.Cleanup(server.Close)
	f.url, f.client = server.URL, server.Client()
	f.client.Jar, _ = cookiejar.New(nil)
	return f
}

func (f *fixture) do(method, path, body string, header ...string) (int, string) {
	f.t.Helper()
	r, err := http.NewRequest(method, f.url+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	res, err := f.client.Do(r)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me before login: %d", status)
	}
	if status, _ := f.do("GET", "/api/v1/stats", ""); status != http.StatusUnauthorized || len(f.asked) != 0 {
		t.Errorf("the API before login: %d %d", status, len(f.asked))
	}
	if status, _ := f.do("POST", "/api/login", `{"name": "guido", "password": "wrong"}`); status != http.StatusUnauthorized {
		t.Errorf("a wrong password: %d", status)
	}
	if status, body := f.do("POST", "/api/login", `{"name": "Guido", "password": "a long password"}`); status != http.StatusOK || !strings.Contains(body, `"name":"guido"`) {
		t.Fatalf("login: %d %s", status, body)
	}
	if status, body := f.do("GET", "/api/me", ""); status != http.StatusOK || !strings.Contains(body, "guido") {
		t.Errorf("me: %d %s", status, body)
	}

	// The API gets the key, and not the cookie.
	if status, body := f.do("GET", "/api/v1/stats/minutes?from=2026-12-17T10:00:00Z", ""); status != http.StatusOK || !strings.Contains(body, `"/v1/stats/minutes"`) {
		t.Errorf("stats: %d %s", status, body)
	}
	asked := f.asked[len(f.asked)-1]
	if asked.Header.Get("Authorization") != "Bearer the-key" || asked.Header.Get("Cookie") != "" || asked.URL.Query().Get("from") != "2026-12-17T10:00:00Z" {
		t.Errorf("the API got %v %v", asked.Header, asked.URL)
	}
	// A change needs the header that only the page sends.
	if status, _ := f.do("POST", "/api/v1/queue/failed/in-1/retry", ""); status != http.StatusForbidden {
		t.Errorf("a change without the header: %d", status)
	}
	if status, _ := f.do("POST", "/api/v1/queue/failed/in-1/retry", "", "X-Misiv-Admin", "1"); status != http.StatusOK {
		t.Errorf("a change: %d", status)
	}

	if status, _ := f.do("POST", "/api/logout", ""); status != http.StatusNoContent {
		t.Errorf("logout: %d", status)
	}
	if status, _ := f.do("GET", "/api/v1/stats", ""); status != http.StatusUnauthorized {
		t.Errorf("the API after logout: %d", status)
	}
}

// A session ends when its user gets another password with the command, or is removed.
func TestPasswordChanged(t *testing.T) {
	f := newFixture(t)
	if status, _ := f.do("POST", "/api/login", `{"name": "guido", "password": "a long password"}`); status != http.StatusOK {
		t.Fatalf("login: %d", status)
	}
	command, err := users.Open(f.users)
	if err != nil {
		t.Fatal(err)
	}
	if err := command.SetPassword("guido", "another password"); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me after another password: %d", status)
	}
	if status, _ := f.do("POST", "/api/login", `{"name": "guido", "password": "another password"}`); status != http.StatusOK {
		t.Fatalf("login with the new password: %d", status)
	}
	if err := command.Remove("guido"); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me after the removal: %d", status)
	}
}

func TestTooOften(t *testing.T) {
	f := newFixture(t)
	for range tries {
		f.do("POST", "/api/login", `{"name": "guido", "password": "wrong"}`)
	}
	if status, _ := f.do("POST", "/api/login", `{"name": "guido", "password": "a long password"}`); status != http.StatusTooManyRequests {
		t.Errorf("after %d wrong passwords: %d", tries, status)
	}
}

func TestPage(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/", "/queue", "/stats/days"} {
		if status, body := f.do("GET", path, ""); status != http.StatusOK || !strings.Contains(body, "the page") {
			t.Errorf("%s: %d %s", path, status, body)
		}
	}
	r, _ := http.NewRequest("GET", f.url+"/assets/app-1234.js", nil)
	res, err := f.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !strings.Contains(res.Header.Get("Cache-Control"), "immutable") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("headers %v", res.Header)
	}
	if status, _ := f.do("GET", "/api/nothing", ""); status != http.StatusNotFound {
		t.Errorf("an unknown API path: %d", status)
	}
}
