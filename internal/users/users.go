// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package users keeps the people who may log in: a name and the hash of a password each, in a
// file only Misiv admin can read.
package users

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/gsid-nl/misiv-admin/internal/password"
)

// Errors of the list.
var (
	ErrExists   = errors.New("there is somebody with that name already")
	ErrNotFound = errors.New("there is nobody with that name")
)

type user struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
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
	// dummy is checked for a name that is not there, so it takes as long as one that is.
	dummy string
}

// Open reads the list in path; there is nobody when the file is not there.
func Open(path string) (*Store, error) {
	s := &Store{path: path, dummy: password.Hash("not a password of anybody")}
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

// Add adds somebody.
func (s *Store) Add(name, pw string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := password.Check(pw); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return err
	}
	if slices.ContainsFunc(s.list, func(u user) bool { return strings.EqualFold(u.Name, name) }) {
		return ErrExists
	}
	return s.save(append(slices.Clone(s.list), user{name, password.Hash(pw)}))
}

// SetPassword gives somebody another password.
func (s *Store) SetPassword(name, pw string) error {
	if err := password.Check(pw); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return err
	}
	i := slices.IndexFunc(s.list, func(u user) bool { return strings.EqualFold(u.Name, name) })
	if i < 0 {
		return ErrNotFound
	}
	list := slices.Clone(s.list)
	list[i].Hash = password.Hash(pw)
	return s.save(list)
}

// Remove removes somebody.
func (s *Store) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.read(); err != nil {
		return err
	}
	i := slices.IndexFunc(s.list, func(u user) bool { return strings.EqualFold(u.Name, name) })
	if i < 0 {
		return ErrNotFound
	}
	return s.save(slices.Delete(slices.Clone(s.list), i, i+1))
}

// Names gives the names of everybody.
func (s *Store) Names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	var names []string
	for _, u := range s.list {
		names = append(names, u.Name)
	}
	return names
}

// Check gives the name of who logs in with a password, as it was added, or false when it is
// not right.
func (s *Store) Check(name, pw string) (string, bool) {
	s.mu.Lock()
	s.fresh()
	i := slices.IndexFunc(s.list, func(u user) bool { return strings.EqualFold(u.Name, name) })
	hash, found := s.dummy, ""
	if i >= 0 {
		hash, found = s.list[i].Hash, s.list[i].Name
	}
	s.mu.Unlock()
	ok, err := password.Verify(hash, pw)
	return found, ok && err == nil && i >= 0
}

// Stamp is what changes when somebody gets another password or is removed: a session of
// before is over then. It is "" for somebody who is not there.
func (s *Store) Stamp(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh()
	for _, u := range s.list {
		if u.Name == name {
			return u.Hash
		}
	}
	return ""
}

// save writes the list, and uses it once it is on the disk. Made by root (sudo misiv-admin
// user:add), the file still belongs to whoever has the folder, so the server can read it.
func (s *Store) save(list []user) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".users-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := sameOwner(f); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), s.path); err != nil {
		return err
	}
	s.list = list
	if info, err := os.Stat(s.path); err == nil {
		s.mod, s.size = info.ModTime(), info.Size()
	}
	return nil
}

// sameOwner gives a new file the owner of its folder, when root makes it.
func sameOwner(f *os.File) error {
	if os.Geteuid() != 0 {
		return nil
	}
	info, err := os.Stat(filepath.Dir(f.Name()))
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return f.Chown(int(st.Uid), int(st.Gid))
}
