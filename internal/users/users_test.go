// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

package users

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

func TestUsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("gui do"); err == nil {
		t.Error("a name with a space was taken")
	}
	link, err := s.Add("guido")
	if err != nil || len(link) < 40 {
		t.Fatalf("add: %q %v", link, err)
	}
	if _, err := s.Add("Guido"); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v %v", info, err)
	}
	if data, _ := os.ReadFile(path); len(data) == 0 || strings.Contains(string(data), link) {
		t.Error("the file has the link")
	}

	// The link, once.
	u, err := s.Invited(link)
	if err != nil || u.Name() != "guido" || len(u.WebAuthnID()) != 32 || len(u.WebAuthnCredentials()) != 0 {
		t.Fatalf("invited: %+v %v", u, err)
	}
	if _, err := s.Invited(link + "x"); !errors.Is(err, ErrLink) {
		t.Errorf("another link: %v", err)
	}
	name, err := s.AddPasskey(link, webauthn.Credential{ID: []byte("one")})
	if err != nil || name != "guido" {
		t.Fatalf("add a passkey: %q %v", name, err)
	}
	if _, err := s.AddPasskey(link, webauthn.Credential{ID: []byte("two")}); !errors.Is(err, ErrLink) {
		t.Errorf("the link twice: %v", err)
	}
	found, ok := s.ByHandle(u.WebAuthnID())
	if !ok || found.Name() != "guido" || len(found.WebAuthnCredentials()) != 1 {
		t.Errorf("by handle: %+v %v", found, ok)
	}
	if _, ok := s.ByHandle([]byte("nobody")); ok {
		t.Error("a handle of nobody")
	}
	if err := s.Used("guido", webauthn.Credential{ID: []byte("one"), Authenticator: webauthn.Authenticator{SignCount: 7}}); err != nil {
		t.Error(err)
	}
	if found, _ := s.ByHandle(u.WebAuthnID()); found.WebAuthnCredentials()[0].Authenticator.SignCount != 7 {
		t.Errorf("used: %+v", found.WebAuthnCredentials())
	}

	// A link is good for a day.
	link, err = s.NewLink("GUIDO")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(LinkLife + time.Minute) }
	if _, err := s.Invited(link); !errors.Is(err, ErrLink) {
		t.Errorf("a link of yesterday: %v", err)
	}
	if list := s.List(); len(list) != 1 || list[0].Passkeys != 1 || !list[0].LinkUntil.IsZero() {
		t.Errorf("list %+v", list)
	}
	s.now = time.Now

	// What a command changes counts at once in the server, which has the file open too.
	command, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp := s.Stamp("guido")
	if stamp == "" || s.Stamp("nobody") != "" {
		t.Errorf("stamps %q", stamp)
	}
	if _, err := command.Add("ada"); err != nil {
		t.Fatal(err)
	}
	if list := s.List(); len(list) != 2 || list[1].Name != "ada" || list[1].LinkUntil.IsZero() {
		t.Errorf("the server does not know who was added: %+v", list)
	}
	if _, err := command.NewLink("guido"); err != nil || s.Stamp("guido") != stamp {
		t.Errorf("a new link ends the sessions: %v", err)
	}
	if _, err := command.Reset("guido"); err != nil {
		t.Fatal(err)
	}
	if s.Stamp("guido") == stamp {
		t.Error("the stamp stays the same without the passkeys")
	}
	if found, _ := s.ByHandle(u.WebAuthnID()); len(found.WebAuthnCredentials()) != 0 {
		t.Errorf("passkeys after a reset: %+v", found)
	}
	if err := command.Remove("guido"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("guido"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	if _, err := s.NewLink("guido"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a link for nobody: %v", err)
	}
}

// Somebody of the time of passwords gets a passkey with a link, like anybody.
func TestFromPasswords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	if err := os.WriteFile(path, []byte(`[{"name": "guido", "hash": "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$a2V5"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if list := s.List(); len(list) != 1 || list[0].Passkeys != 0 || s.Stamp("guido") != "" {
		t.Errorf("list %+v", list)
	}
	link, err := s.NewLink("guido")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := s.Invited(link); err != nil || len(u.WebAuthnID()) != 32 || s.Stamp("guido") == "" {
		t.Errorf("invited %+v %v", u, err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "argon2id") {
		t.Error("the password stays in the file")
	}
}
