// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Command misiv-admin is the page to look after a Misiv server: its statistics, its queue and
// what it could not take in. It runs next to the server and talks to its administration API.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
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

	"golang.org/x/term"

	"github.com/gsid-nl/misiv-admin/internal/config"
	"github.com/gsid-nl/misiv-admin/internal/users"
	webserver "github.com/gsid-nl/misiv-admin/internal/web"
	"github.com/gsid-nl/misiv-admin/web"
)

// version is set when the package is built.
var version = "dev"

const usage = `misiv-admin [--config FILE] COMMAND

  serve             serve the page (what it does without a command)
  user:add NAME     let somebody log in; asks for the password, or makes one
  user:password NAME
                    give somebody another password
  user:remove NAME  take somebody away
  user:list         who may log in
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
	wants := map[string]int{"serve": 0, "user:add": 1, "user:password": 1, "user:remove": 1, "user:list": 0, "version": 0}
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
	case "user:add", "user:password":
		pw, made, err := newPassword(stdin)
		if err != nil {
			return err
		}
		if command == "user:add" {
			err = people.Add(rest[0], pw)
		} else {
			err = people.SetPassword(rest[0], pw)
		}
		if err == nil && made {
			fmt.Fprintln(stdout, "The password is:", pw)
		}
		return err
	case "user:remove":
		return people.Remove(rest[0])
	case "user:list":
		for _, name := range people.Names() {
			fmt.Fprintln(stdout, name)
		}
		return nil
	}
	return serve(ctx, c, people)
}

// newPassword reads a password twice on a terminal, or once from a pipe. An empty one makes a
// new one.
func newPassword(stdin io.Reader) (pw string, made bool, err error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(os.Stderr, "Password (empty makes one): ")
		first, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", false, err
		}
		if len(first) > 0 {
			fmt.Fprint(os.Stderr, "Again: ")
			second, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return "", false, err
			}
			if string(first) != string(second) {
				return "", false, errors.New("the two passwords are not the same")
			}
		}
		pw = string(first)
	} else {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", false, err
		}
		pw = strings.TrimRight(line, "\r\n")
	}
	if pw == "" {
		return rand.Text()[:20], true, nil
	}
	return pw, false, nil
}

func serve(ctx context.Context, c config.Config, people *users.Store) error {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	key, err := os.ReadFile(c.KeyFile)
	if err != nil {
		return fmt.Errorf("the key for the administration API: %w\n\nMake one with: misiv-server key:add misiv-admin > %s", err, c.KeyFile)
	}
	if len(people.Names()) == 0 {
		log.Warn("nobody can log in yet: add somebody with misiv-admin user:add NAME")
	}
	handler := webserver.New(webserver.Options{
		Users: people, API: c.API, Key: strings.TrimSpace(string(key)), Page: web.Page(), Version: version, Log: log,
	})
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
	log.Info("started", "version", version, "listen", listener.Addr().String(), "api", c.API.String())
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
