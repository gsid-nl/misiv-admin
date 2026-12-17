// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package files writes the files of Misiv admin, which only the program may read.
package files

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Write puts data in a file of its own, readable by its owner only, which takes the place of
// what was there at once. Made by root (sudo misiv-admin user:add), the file still belongs to
// whoever has the folder, so the server can read it.
func Write(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := sameOwner(f, dir); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func sameOwner(f *os.File, dir string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return f.Chown(int(st.Uid), int(st.Gid))
}
