// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

package config

import "testing"

func TestPageURL(t *testing.T) {
	for value, want := range map[string]string{
		"":                                     "http://localhost:8095/",
		"https://Mail.Example.com/misiv-admin": "https://mail.example.com/misiv-admin/",
		"http://localhost:9000":                "http://localhost:9000/",
		"https://mail.example.com:8443/":       "https://mail.example.com:8443/",
	} {
		u, err := pageURL(value, "8095")
		if err != nil || u.String() != want {
			t.Errorf("%q: %v %v", value, u, err)
		}
	}
	for _, value := range []string{"http://mail.example.com/", "https://127.0.0.1/", "http://127.0.0.1:8094/", "https://[::1]/", "ftp://localhost/", "https://mail.example.com/?a=b", "mail.example.com"} {
		if _, err := pageURL(value, "8094"); err == nil {
			t.Errorf("%q was taken", value)
		}
	}
}
