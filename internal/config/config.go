// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Package config reads the settings of Misiv admin: a file of NAME=value lines, overridden by
// the environment.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DefaultFile is read when it exists and no --config is given.
const DefaultFile = "/etc/misiv-admin/misiv-admin.conf"

// Config is what Misiv admin needs.
type Config struct {
	// Listen is where the page is served, without TLS: a web server or an SSH tunnel in front
	// of it does that.
	Listen string
	// URL is where people open the page. The passkeys are made for its host, and the links to
	// make one point to it.
	URL *url.URL
	// API is where the administration API of Misiv server is.
	API *url.URL
	// KeyFile has the key for that API, DataDir the people who may log in.
	KeyFile string
	DataDir string
	// LessorMQ is the LessorMQ that Misiv server sends through, or nil to leave it out, and
	// LessorMQKeyFile has a key of its tenant with the scope admin.
	LessorMQ        *url.URL
	LessorMQKeyFile string
}

var defaults = map[string]string{
	"MISIV_ADMIN_APP_LISTEN":   "127.0.0.1:8094",
	"MISIV_ADMIN_APP_URL":      "",
	"MISIV_ADMIN_APP_API":      "http://127.0.0.1:8091",
	"MISIV_ADMIN_APP_KEY_FILE": "",
	"MISIV_ADMIN_APP_DATA_DIR": "/var/lib/misiv-admin",

	"MISIV_ADMIN_APP_LESSORMQ_URL":      "",
	"MISIV_ADMIN_APP_LESSORMQ_KEY_FILE": "",
}

// Load reads the configuration from a file, or DefaultFile when path is empty, and the
// environment.
func Load(path string) (Config, error) {
	values := map[string]string{}
	for name, value := range defaults {
		values[name] = value
	}
	file := path
	if file == "" {
		file = DefaultFile
	}
	if err := readFile(file, values); err != nil && (path != "" || !errors.Is(err, fs.ErrNotExist)) {
		return Config{}, err
	}
	for name := range defaults {
		if value, set := os.LookupEnv(name); set {
			values[name] = value
		}
	}
	return parse(values)
}

func readFile(path string, values map[string]string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok {
			return fmt.Errorf("%s:%d: expected NAME=value", path, n)
		}
		if _, known := defaults[name]; !known {
			return fmt.Errorf("%s:%d: there is no setting %s", path, n, name)
		}
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[name] = value
	}
	return scanner.Err()
}

func parse(values map[string]string) (Config, error) {
	c := Config{Listen: values["MISIV_ADMIN_APP_LISTEN"], KeyFile: values["MISIV_ADMIN_APP_KEY_FILE"], DataDir: values["MISIV_ADMIN_APP_DATA_DIR"]}
	_, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return Config{}, fmt.Errorf("MISIV_ADMIN_APP_LISTEN is an address and a port, such as 127.0.0.1:8094: %v", err)
	}
	if c.URL, err = pageURL(values["MISIV_ADMIN_APP_URL"], port); err != nil {
		return Config{}, err
	}
	api, err := url.Parse(values["MISIV_ADMIN_APP_API"])
	if err != nil || (api.Scheme != "http" && api.Scheme != "https") || api.Host == "" || api.Path != "" && api.Path != "/" {
		return Config{}, fmt.Errorf("MISIV_ADMIN_APP_API is the address of the administration API, such as http://127.0.0.1:8091")
	}
	api.Path = ""
	c.API = api
	if !filepath.IsAbs(c.DataDir) {
		return Config{}, errors.New("MISIV_ADMIN_APP_DATA_DIR is a path from /")
	}
	if c.KeyFile == "" {
		c.KeyFile = filepath.Join(c.DataDir, "api-key")
	}
	if value := values["MISIV_ADMIN_APP_LESSORMQ_URL"]; value != "" {
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" && u.Path != "/" {
			return Config{}, fmt.Errorf("MISIV_ADMIN_APP_LESSORMQ_URL is the address of LessorMQ, such as http://127.0.0.1:8099")
		}
		u.Path = ""
		c.LessorMQ = u
	}
	c.LessorMQKeyFile = values["MISIV_ADMIN_APP_LESSORMQ_KEY_FILE"]
	if c.LessorMQKeyFile == "" {
		c.LessorMQKeyFile = filepath.Join(c.DataDir, "lessormq-key")
	}
	return c, nil
}

// pageURL reads MISIV_ADMIN_APP_URL: https, or http on localhost, which a browser trusts with a
// passkey too. Without it the page is on localhost at the port it listens on: through an SSH
// tunnel.
func pageURL(value, port string) (*url.URL, error) {
	if value == "" {
		value = "http://localhost:" + port + "/"
	}
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		!(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "localhost") || net.ParseIP(u.Hostname()) != nil {
		return nil, fmt.Errorf("MISIV_ADMIN_APP_URL is where the page is opened, with https (or http://localhost), "+
			"and a name, not an IP address: such as https://mail.example.com/misiv-admin/, not %q", value)
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	u.Host = strings.ToLower(u.Host)
	return u, nil
}
