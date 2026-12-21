// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package users keeps the people who may log in and their passkeys, in a file only Misiv admin
// can read. Somebody gets a passkey through a link that a command of misiv-admin makes: it can
// be used once, for a day.
package users

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/gsid-nl/misiv-admin/internal/files"
)

// LinkLife is how long a link to make a passkey can be used.
const LinkLife = 24 * time.Hour

// Errors of the list.
var (
	ErrExists   = errors.New("there is somebody with that name already")
	ErrNotFound = errors.New("there is nobody with that name")
	ErrLink     = errors.New("this link is not right, or no longer: ask for a new one")
)

// Passkey is a passkey of somebody.
type Passkey struct {
	Credential webauthn.Credential `json:"credential"`
	Added      time.Time           `json:"added"`
	Used       time.Time           `json:"used,omitzero"`
}

type link struct {
	// Hash is the SHA-256 of the token in the link, in hex: the file does not have the link.
	Hash  string    `json:"hash"`
	Until time.Time `json:"until"`
}

type user struct {
	Name string `json:"name"`
	// ID is the user handle of the passkeys: random, so a passkey does not give away the name.
	ID []byte `json:"id,omitempty"`
	// Stamp changes when the passkeys of somebody are taken away: a session of before ends.
	Stamp    string    `json:"stamp,omitempty"`
	Passkeys []Passkey `json:"passkeys,omitempty"`
	Link     *link     `json:"link,omitempty"`
}

// User is somebody, as WebAuthn asks for it.
type User struct {
	name  string
	id    []byte
	creds []webauthn.Credential
}

func (u User) WebAuthnID() []byte                         { return u.id }
func (u User) WebAuthnName() string                       { return u.name }
func (u User) WebAuthnDisplayName() string                { return u.name }
func (u User) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// Name is the name of somebody, as it was added.
func (u User) Name() string { return u.name }

func (u *user) webAuthn() User {
	creds := make([]webauthn.Credential, len(u.Passkeys))
	for i, p := range u.Passkeys {
		creds[i] = p.Credential
	}
	return User{name: u.Name, id: u.ID, creds: creds}
}

// Info is what the list says about somebody.
type Info struct {
	Name     string
	Passkeys int
	// LinkUntil is until when a link to make a passkey can be used, or zero when there is none.
	LinkUntil time.Time
}

// Store is the list of people, in a file. A change of the file, by the commands of misiv-admin,
// counts at once in the running server too.
type Store struct {
	path string
	mu   sync.Mutex
	list []user
	// mod and size are those of the file when it was read.
	mod  time.Time
	size int64
	// now is the time; tests set it.
	now func() time.Time
}

// Open reads the list in path; there is nobody when the file is not there.
func Open(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now}
	if err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

// read reads the file again when it changed since the last time.
func (s *Store) read() error {
	info, err := os.Stat(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		s.list, s.mod, s.size = nil, time.Time{}, 0
		return nil
	}
	if err != nil {
		return err
	}
	if info.ModTime().Equal(s.mod) && info.Size() == s.size {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var list []user
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	s.list, s.mod, s.size = list, info.ModTime(), info.Size()
	return nil
}

// fresh reads the file again when it changed. When that fails, what was read before stays.
func (s *Store) fresh() {
	_ = s.read()
}

// checkName tells whether a name can be used: letters, digits, dots, dashes and @.
func checkName(name string) error {
	if name == "" || len(name) > 100 || strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".-_@", r)
	}) {
		return fmt.Errorf("a name has letters, digits, dots, dashes and @, and at most 100 of them: %q", name)
	}
	return nil
}

func (s *Store) find(name string) int {
	return slices.IndexFunc(s.list, func(u user) bool { return strings.EqualFold(u.Name, name) })
}

// change reads the list, lets do change the copy of somebody, and saves it.
func (s *Store) change(name string, do func(u *user) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return err
	}
	i := s.find(name)
	if i < 0 {
		return ErrNotFound
	}
	list := slices.Clone(s.list)
	one := list[i]
	one.Passkeys = slices.Clone(one.Passkeys)
	if err := do(&one); err != nil {
		return err
	}
	list[i] = one
	return s.save(list)
}

// newLink gives somebody a new link to make a passkey, in the place of one of before, and
// gives its token.
func (s *Store) newLink(u *user) string {
	if len(u.ID) == 0 {
		// Somebody of before the passkeys, with a password.
		u.ID = make([]byte, 32)
		rand.Read(u.ID)
	}
	if u.Stamp == "" {
		u.Stamp = rand.Text()
	}
	token := rand.Text() + rand.Text()
	u.Link = &link{Hash: hash(token), Until: s.now().Add(LinkLife).UTC().Truncate(time.Second)}
	return token
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Add adds somebody, and gives the token of the link to make a passkey.
func (s *Store) Add(name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return "", err
	}
	if s.find(name) >= 0 {
		return "", ErrExists
	}
	u := user{Name: name}
	token := s.newLink(&u)
	return token, s.save(append(slices.Clone(s.list), u))
}

// NewLink gives somebody a new link to make another passkey: for another device, or for one
// that was lost. A link of before can no longer be used.
func (s *Store) NewLink(name string) (string, error) {
	var token string
	err := s.change(name, func(u *user) error {
		token = s.newLink(u)
		return nil
	})
	return token, err
}

// Reset takes the passkeys of somebody away, which ends the sessions, and gives a new link.
func (s *Store) Reset(name string) (string, error) {
	var token string
	err := s.change(name, func(u *user) error {
		u.Passkeys, u.Stamp = nil, rand.Text()
		token = s.newLink(u)
		return nil
	})
	return token, err
}

// Remove removes somebody.
func (s *Store) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return err
	}
	i := s.find(name)
	if i < 0 {
		return ErrNotFound
	}
	return s.save(slices.Delete(slices.Clone(s.list), i, i+1))
}

// List says who may log in.
func (s *Store) List() []Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	var list []Info
	for _, u := range s.list {
		one := Info{Name: u.Name, Passkeys: len(u.Passkeys)}
		if u.Link != nil && s.now().Before(u.Link.Until) {
			one.LinkUntil = u.Link.Until
		}
		list = append(list, one)
	}
	return list
}

// invited gives the index of who has a link with this token that can still be used, or -1.
func (s *Store) invited(token string) int {
	h, now := hash(token), s.now()
	for i, u := range s.list {
		if u.Link != nil && subtle.ConstantTimeCompare([]byte(u.Link.Hash), []byte(h)) == 1 && now.Before(u.Link.Until) {
			return i
		}
	}
	return -1
}

// Invited gives who has a link with this token, while it can be used.
func (s *Store) Invited(token string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	i := s.invited(token)
	if i < 0 {
		return User{}, ErrLink
	}
	return s.list[i].webAuthn(), nil
}

// AddPasskey adds the passkey made with a link, which can then no longer be used, and gives
// whose it is.
func (s *Store) AddPasskey(token string, cred webauthn.Credential) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return "", err
	}
	i := s.invited(token)
	if i < 0 {
		return "", ErrLink
	}
	list := slices.Clone(s.list)
	one := list[i]
	one.Passkeys = append(slices.Clone(one.Passkeys), Passkey{Credential: cred, Added: s.now().UTC().Truncate(time.Second)})
	one.Link = nil
	list[i] = one
	return one.Name, s.save(list)
}

// ByHandle gives whose passkey has this user handle.
func (s *Store) ByHandle(handle []byte) (User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	for i := range s.list {
		if len(s.list[i].ID) > 0 && subtle.ConstantTimeCompare(s.list[i].ID, handle) == 1 {
			return s.list[i].webAuthn(), true
		}
	}
	return User{}, false
}

// Used keeps what a login with a passkey changed in it (its counter, whether it is backed up)
// and when that was.
func (s *Store) Used(name string, cred webauthn.Credential) error {
	return s.change(name, func(u *user) error {
		for i := range u.Passkeys {
			if string(u.Passkeys[i].Credential.ID) == string(cred.ID) {
				u.Passkeys[i].Credential, u.Passkeys[i].Used = cred, s.now().UTC().Truncate(time.Second)
				return nil
			}
		}
		return ErrNotFound
	})
}

// Stamp is what changes when the passkeys of somebody are taken away or somebody is removed:
// a session of before is over then. It is "" for somebody who is not there.
func (s *Store) Stamp(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	for _, u := range s.list {
		if u.Name == name {
			return u.Stamp
		}
	}
	return ""
}

// save writes the list, and uses it once it is on the disk.
func (s *Store) save(list []user) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := files.Write(s.path, append(data, '\n')); err != nil {
		return err
	}
	s.list = list
	if info, err := os.Stat(s.path); err == nil {
		s.mod, s.size = info.ModTime(), info.Size()
	}
	return nil
}
