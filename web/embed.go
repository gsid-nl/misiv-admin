// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package web holds the built page (web/dist), which goes into the binary. make web builds it;
// without that the binary serves a note in its place.
package web

import (
	"embed"
	"io/fs"
)

// dist always has .keep, copied from public by Vite, so the pattern matches before the first
// build too.
//
//go:embed all:dist
var dist embed.FS

// Page gives the built page, or nil when it was not built.
func Page() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
