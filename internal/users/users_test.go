// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

package users

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestUsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Add("guido", "short"); err == nil {
		t.Error("a short password was taken")
	}
	if err := s.Add("gui do", "a long password"); err == nil {
		t.Error("a name with a space was taken")
	}
	if err := s.Add("guido", "a long password"); err != nil {
		t.Fatal(err)
	}
	if err := s.Add("Guido", "another password"); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v %v", info, err)
	}

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if name, ok := s.Check("GUIDO", "a long password"); !ok || name != "guido" {
		t.Errorf("check: %q %v", name, ok)
	}
	if _, ok := s.Check("guido", "a wrong password"); ok {
		t.Error("a wrong password is right")
	}
	if _, ok := s.Check("nobody", "a long password"); ok {
		t.Error("nobody logged in")
	}
	if err := s.SetPassword("guido", "a new password"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Check("guido", "a new password"); !ok {
		t.Error("the new password is not right")
	}
	if err := s.Add("ada", "her own password"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("guido"); err != nil {
		t.Fatal(err)
	}
	if names := s.Names(); !slices.Equal(names, []string{"ada"}) {
		t.Errorf("names %v", names)
	}
	if err := s.Remove("guido"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}

	// What a command changes counts at once in the server, which has the file open too.
	command, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp := s.Stamp("ada")
	if stamp == "" || s.Stamp("guido") != "" {
		t.Errorf("stamps %q %q", stamp, s.Stamp("guido"))
	}
	if err := command.Add("bob", "his own password"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Check("bob", "his own password"); !ok {
		t.Error("the server does not know who was added")
	}
	if err := command.SetPassword("ada", "a newer password"); err != nil {
		t.Fatal(err)
	}
	if s.Stamp("ada") == stamp {
		t.Error("the stamp stays the same with another password")
	}
}
