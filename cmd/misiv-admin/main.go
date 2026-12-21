// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Command misiv-admin is the page to look after a Misiv server: its statistics, its queue and
// what it could not take in. It runs next to the server and talks to its administration API.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gsid-nl/misiv-admin/internal/config"
	"github.com/gsid-nl/misiv-admin/internal/files"
	"github.com/gsid-nl/misiv-admin/internal/users"
	webserver "github.com/gsid-nl/misiv-admin/internal/web"
	"github.com/gsid-nl/misiv-admin/web"
)

// version is set when the package is built.
var version = "dev"

const usage = `misiv-admin [--config FILE] COMMAND

  serve             serve the page (what it does without a command)
  user:add NAME     let somebody log in: gives a link to make a passkey with
  user:passkey NAME a new link, for another passkey (another device, or a lost one)
  user:reset NAME   take the passkeys of somebody away and log them out; gives a new link
  user:remove NAME  take somebody away
  user:list         who may log in
  lessormq:key URL  make a key for the LessorMQ at URL, with a key of its tenant that has
                    the scope admin on stdin (MISIV_LESSORMQ_KEY of Misiv server)
  version           the version
`

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "misiv-admin:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("misiv-admin", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), usage) }
	file := flags.String("config", "", "the configuration file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	command, rest := "serve", flags.Args()
	if len(rest) > 0 {
		command, rest = rest[0], rest[1:]
	}
	wants := map[string]int{"serve": 0, "user:add": 1, "user:passkey": 1, "user:reset": 1, "user:remove": 1, "user:list": 0, "lessormq:key": 1, "version": 0}
	n, known := wants[command]
	if !known || len(rest) != n {
		return fmt.Errorf("%q is not a command\n\n%s", strings.Join(flags.Args(), " "), usage)
	}
	if command == "version" {
		fmt.Fprintln(stdout, version)
		return nil
	}
	c, err := config.Load(*file)
	if err != nil {
		return err
	}
	people, err := users.Open(filepath.Join(c.DataDir, "users.json"))
	if err != nil {
		return err
	}
	switch command {
	case "user:add", "user:passkey", "user:reset":
		link := map[string]func(string) (string, error){"user:add": people.Add, "user:passkey": people.NewLink, "user:reset": people.Reset}[command]
		token, err := link(rest[0])
		if err != nil {
			return err
		}
		showLink(stdout, c, token)
		return nil
	case "user:remove":
		return people.Remove(rest[0])
	case "user:list":
		for _, one := range people.List() {
			passkeys := fmt.Sprintf("%d passkeys", one.Passkeys)
			switch one.Passkeys {
			case 0:
				passkeys = "no passkey yet"
			case 1:
				passkeys = "1 passkey"
			}
			if !one.LinkUntil.IsZero() {
				passkeys += ", a link until " + one.LinkUntil.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintf(stdout, "%s\t%s\n", one.Name, passkeys)
		}
		return nil
	case "lessormq:key":
		return lessorMQKey(ctx, rest[0], c.LessorMQKeyFile, stdin, stdout)
	}
	return serve(ctx, c, people)
}

// showLink says where to make the passkey.
func showLink(stdout io.Writer, c config.Config, token string) {
	fmt.Fprintf(stdout, "Open this link within %d hours, on the device that is to keep the passkey (it works once):\n\n  %s#passkey=%s\n\n",
		int(users.LinkLife.Hours()), c.URL, token)
	if c.URL.Hostname() == "localhost" {
		fmt.Fprintf(stdout, "That is through an SSH tunnel: ssh -L %s:%s SERVER. Or set MISIV_ADMIN_APP_URL to where the page is.\n",
			c.URL.Port(), c.Listen)
	}
}

// lessorMQKey makes a key of its own for misiv-admin in the tenant of Misiv server, with the
// scope admin, and keeps it in file.
func lessorMQKey(ctx context.Context, address, file string, stdin io.Reader, stdout io.Writer) error {
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	admin := strings.TrimSpace(line)
	if admin == "" {
		return errors.New("give a key of the tenant with the scope admin on stdin")
	}
	body, _ := json.Marshal(map[string]any{"name": "misiv-admin", "scopes": []string{"admin"}})
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+"/v1/api-keys", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+admin)
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		Secret string `json:"secret"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil && res.StatusCode == http.StatusCreated {
		return fmt.Errorf("LessorMQ: %w", err)
	}
	if res.StatusCode != http.StatusCreated || out.Secret == "" {
		return fmt.Errorf("LessorMQ made no key: %s %s", res.Status, out.Detail)
	}
	if err := files.Write(file, []byte(out.Secret+"\n")); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "The key is in %s. Set MISIV_ADMIN_APP_LESSORMQ_URL=%s if it is not yet, and restart misiv-admin.\n", file, address)
	return nil
}

func serve(ctx context.Context, c config.Config, people *users.Store) error {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	key, err := os.ReadFile(c.KeyFile)
	if err != nil {
		return fmt.Errorf("the key for the administration API: %w\n\nMake one with: misiv-server key:add misiv-admin > %s", err, c.KeyFile)
	}
	can := 0
	for _, one := range people.List() {
		can += one.Passkeys
	}
	if can == 0 {
		log.Warn("nobody can log in yet: add somebody with misiv-admin user:add NAME, and make a passkey with the link")
	}
	o := webserver.Options{Users: people, URL: c.URL, API: c.API, Key: strings.TrimSpace(string(key)), Page: web.Page(), Version: version, Log: log}
	if c.LessorMQ != nil {
		key, err := os.ReadFile(c.LessorMQKeyFile)
		if err != nil {
			log.Warn("LessorMQ is left out: there is no key for it; make one with misiv-admin lessormq:key", "error", err)
		} else {
			o.LessorMQ, o.LessorMQKey = c.LessorMQ, strings.TrimSpace(string(key))
		}
	}
	handler, err := webserver.New(o)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	lessorMQ := "none"
	if o.LessorMQ != nil {
		lessorMQ = o.LessorMQ.String()
	}
	log.Info("started", "version", version, "listen", listener.Addr().String(), "url", c.URL.String(), "api", c.API.String(), "lessormq", lessorMQ)
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
