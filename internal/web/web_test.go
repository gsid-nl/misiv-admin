// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"encoding/json"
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

	"github.com/descope/virtualwebauthn"

	"github.com/gsid-nl/misiv-admin/internal/users"
)

// origin is where the page is for the passkeys of the tests. The browser of the test is the
// virtual authenticator, which says it is there; the server is on 127.0.0.1.
const origin = "https://localhost:8094"

var rp = virtualwebauthn.RelyingParty{ID: "localhost", Name: "Misiv admin", Origin: origin}

type fixture struct {
	t      *testing.T
	url    string
	client *http.Client
	// users is the file with the people who may log in, and link the one to make a passkey
	// for guido.
	users string
	link  string
	// device is the authenticator of guido, with the passkey it made.
	device *device
	// asked are the requests the administration API got, and lessorAsked those of LessorMQ.
	asked, lessorAsked []*http.Request
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"path": "`+r.URL.Path+`"}`)
	}))
	t.Cleanup(api.Close)
	lessor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lessorAsked = append(f.lessorAsked, r)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"path": "`+r.URL.EscapedPath()+`"}`)
	}))
	t.Cleanup(lessor.Close)
	lessorURL, _ := url.Parse(lessor.URL)
	f.users = filepath.Join(t.TempDir(), "users.json")
	people, err := users.Open(f.users)
	if err != nil {
		t.Fatal(err)
	}
	if f.link, err = people.Add("guido"); err != nil {
		t.Fatal(err)
	}
	apiURL, _ := url.Parse(api.URL)
	page := fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>the page")}, "assets/app-1234.js": {Data: []byte("app()")}}
	// httptest serves on 127.0.0.1, where a browser takes a __Host- cookie without HTTPS. The
	// jar of Go does not, so the test uses TLS.
	pageURL, _ := url.Parse(origin + "/")
	handler, err := New(Options{Users: people, URL: pageURL, API: apiURL, Key: "the-key", LessorMQ: lessorURL, LessorMQKey: "the-lessormq-key", Page: page, Version: "1.0", Log: slog.New(slog.NewTextHandler(t.Output(), nil))})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(handler)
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

type device struct {
	auth virtualwebauthn.Authenticator
	cred virtualwebauthn.Credential
}

type begun struct {
	Ceremony string          `json:"ceremony"`
	Options  json.RawMessage `json:"options"`
	Name     string          `json:"name"`
}

func (f *fixture) begin(path, body string) (begun, int) {
	f.t.Helper()
	status, text := f.do("POST", path, body)
	var b begun
	if status == http.StatusOK {
		if err := json.Unmarshal([]byte(text), &b); err != nil {
			f.t.Fatal(err)
		}
	}
	return b, status
}

func finishBody(ceremony, credential string) string {
	data, _ := json.Marshal(map[string]any{"ceremony": ceremony, "credential": json.RawMessage(credential)})
	return string(data)
}

// passkey makes a passkey with a link, as a browser does, which logs in. It gives the device
// that keeps the passkey.
func (f *fixture) passkey(link string) (*device, int, string) {
	f.t.Helper()
	b, status := f.begin("/api/passkey/begin", `{"link": "`+link+`"}`)
	if status != http.StatusOK {
		return nil, status, ""
	}
	opts, err := virtualwebauthn.ParseAttestationOptions(string(b.Options))
	if err != nil {
		f.t.Fatal(err)
	}
	d := &device{
		auth: virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(opts.UserID)}),
		cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
	status, body := f.do("POST", "/api/passkey/finish", finishBody(b.Ceremony, virtualwebauthn.CreateAttestationResponse(rp, d.auth, d.cred, *opts)))
	if status == http.StatusOK {
		d.auth.AddCredential(d.cred)
	}
	return d, status, body
}

// login logs in with the passkey of a device.
func (f *fixture) login(d *device) (int, string) {
	f.t.Helper()
	b, status := f.begin("/api/login/begin", "")
	if status != http.StatusOK {
		f.t.Fatalf("login begin: %d", status)
	}
	opts, err := virtualwebauthn.ParseAssertionOptions(string(b.Options))
	if err != nil {
		f.t.Fatal(err)
	}
	return f.do("POST", "/api/login/finish", finishBody(b.Ceremony, virtualwebauthn.CreateAssertionResponse(rp, d.auth, d.cred, *opts)))
}

// loggedIn makes the passkey of guido.
func (f *fixture) loggedIn() string {
	f.t.Helper()
	d, status, body := f.passkey(f.link)
	if status != http.StatusOK {
		f.t.Fatalf("passkey: %d %s", status, body)
	}
	f.device = d
	return body
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me before login: %d", status)
	}
	if status, _ := f.do("GET", "/api/v1/stats", ""); status != http.StatusUnauthorized || len(f.asked) != 0 {
		t.Errorf("the API before login: %d %d", status, len(f.asked))
	}
	// A passkey of somebody else.
	stranger := &device{auth: virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte("stranger")}),
		cred: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)}
	stranger.auth.AddCredential(stranger.cred)
	if status, _ := f.login(stranger); status != http.StatusUnauthorized {
		t.Errorf("a passkey of somebody else: %d", status)
	}
	// Making the passkey logs in.
	if body := f.loggedIn(); !strings.Contains(body, `"name":"guido"`) {
		t.Fatalf("passkey: %s", body)
	}
	if status, body := f.do("GET", "/api/me", ""); status != http.StatusOK || !strings.Contains(body, "guido") {
		t.Errorf("me: %d %s", status, body)
	}
	f.do("POST", "/api/logout", "")
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me after logout: %d", status)
	}
	if status, body := f.login(f.device); status != http.StatusOK || !strings.Contains(body, `"name":"guido"`) {
		t.Fatalf("login: %d %s", status, body)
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

func TestLessorMQ(t *testing.T) {
	f := newFixture(t)
	if status, _ := f.do("GET", "/api/lessormq/v1/queues", ""); status != http.StatusUnauthorized || len(f.lessorAsked) != 0 {
		t.Errorf("before login: %d %d", status, len(f.lessorAsked))
	}
	// The page shows LessorMQ after the login too, not only after a reload.
	if body := f.loggedIn(); !strings.Contains(body, `"lessormq":true`) {
		t.Fatalf("login: %s", body)
	}
	if status, body := f.do("GET", "/api/me", ""); status != http.StatusOK || !strings.Contains(body, `"lessormq":true`) {
		t.Errorf("me: %d %s", status, body)
	}
	if status, body := f.do("GET", "/api/lessormq/v1/queues/misiv.out/history?period=1h", ""); status != http.StatusOK || !strings.Contains(body, `"/v1/queues/misiv.out/history"`) {
		t.Errorf("history: %d %s", status, body)
	}
	asked := f.lessorAsked[len(f.lessorAsked)-1]
	if asked.Header.Get("Authorization") != "Bearer the-lessormq-key" || asked.Header.Get("Cookie") != "" || asked.URL.Query().Get("period") != "1h" {
		t.Errorf("LessorMQ got %v %v", asked.Header, asked.URL)
	}
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"POST", "/api/lessormq/v1/messages/01J/replay", http.StatusOK},
		{"PATCH", "/api/lessormq/v1/queues/misiv.out", http.StatusOK},
		{"POST", "/api/lessormq/v1/queues/misiv.out/purge", http.StatusOK},
		{"DELETE", "/api/lessormq/v1/messages/01J", http.StatusOK},
		// The keys and the tenants are not for the page; nor is a name with a slash in it.
		{"GET", "/api/lessormq/v1/api-keys", http.StatusForbidden},
		{"POST", "/api/lessormq/v1/api-keys", http.StatusForbidden},
		{"GET", "/api/lessormq/v1/tenants", http.StatusForbidden},
		{"PATCH", "/api/lessormq/v1/tenant", http.StatusForbidden},
		{"DELETE", "/api/lessormq/v1/messages/a%2F..%2F..%2Fapi-keys", http.StatusOK},
		{"GET", "/api/lessormq/v1/queues/a%2Fb/c/workers", http.StatusForbidden},
	} {
		if status, body := f.do(c.method, c.path, "", "X-Misiv-Admin", "1"); status != c.status {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
	}
	if got := f.lessorAsked[len(f.lessorAsked)-1].URL.EscapedPath(); got != "/v1/messages/a%2F..%2F..%2Fapi-keys" {
		t.Errorf("LessorMQ got the path %s", got)
	}
}

// A link works once, for whom it was made. A reset ends the sessions and the passkeys.
func TestLinks(t *testing.T) {
	f := newFixture(t)
	if _, status, _ := f.passkey("wrong"); status != http.StatusNotFound {
		t.Errorf("a wrong link: %d", status)
	}
	f.loggedIn()
	if _, status, _ := f.passkey(f.link); status != http.StatusNotFound {
		t.Errorf("a link twice: %d", status)
	}
	// The answer to a login does not make a passkey.
	b, _ := f.begin("/api/login/begin", "")
	if status, _ := f.do("POST", "/api/passkey/finish", finishBody(b.Ceremony, `{}`)); status != http.StatusBadRequest {
		t.Errorf("a login as a passkey: %d", status)
	}

	command, err := users.Open(f.users)
	if err != nil {
		t.Fatal(err)
	}
	// Another passkey, for another device: the first still works.
	link, err := command.NewLink("guido")
	if err != nil {
		t.Fatal(err)
	}
	second, status, _ := f.passkey(link)
	if status != http.StatusOK {
		t.Fatalf("a second passkey: %d", status)
	}
	if status, _ := f.login(f.device); status != http.StatusOK {
		t.Errorf("the first passkey after a second: %d", status)
	}
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusOK {
		t.Errorf("me after a new link: %d", status)
	}

	link, err = command.Reset("guido")
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := f.do("GET", "/api/me", ""); status != http.StatusUnauthorized {
		t.Errorf("me after a reset: %d", status)
	}
	for _, d := range []*device{f.device, second} {
		if status, _ := f.login(d); status != http.StatusUnauthorized {
			t.Errorf("a passkey after a reset: %d", status)
		}
	}
	if _, status, _ := f.passkey(link); status != http.StatusOK {
		t.Errorf("a passkey after a reset: %d", status)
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
		f.passkey("wrong")
	}
	if _, status, _ := f.passkey(f.link); status != http.StatusTooManyRequests {
		t.Errorf("after %d wrong links: %d", tries, status)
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
