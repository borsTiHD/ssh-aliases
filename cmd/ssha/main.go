package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/borsTiHD/ssh-aliases/internal/ssha"
	"github.com/borsTiHD/ssh-aliases/internal/update"
)

var version = "dev"
var updateURL string

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

// selfInstaller returns nil unless this is a release build that checks its own
// release source: downloads must come from where the version was announced.
func selfInstaller(endpoint string) *update.Installer {
	releases, ok := strings.CutSuffix(updateURL, "/latest/download/version.json")
	if version == "dev" || !ok || endpoint != updateURL {
		return nil
	}
	path, err := os.Executable()
	if err != nil {
		return nil
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return nil
	}
	return &update.Installer{ReleasesURL: releases, Path: path}
}

// isTerminal also accepts devices such as /dev/null; reading an answer from
// there ends immediately and counts as no.
func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func main() {
	os.Exit(run())
}

func run() int {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		select {
		case sig := <-signals:
			cancel(ssha.SignalError{Signal: sig.(syscall.Signal)})
		case <-ctx.Done():
		}
	}()

	app := ssha.App{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr,
		Version:         buildVersion(),
		ConfigHome:      os.Getenv("XDG_CONFIG_HOME"),
		InitUpdateCheck: os.Getenv("SSHA_INIT_UPDATE_CHECK") == "1",
		Interactive:     isTerminal(os.Stdin) && isTerminal(os.Stdout),
	}
	endpoint := updateURL
	if value, ok := os.LookupEnv("SSHA_UPDATE_URL"); ok {
		endpoint = value
	}
	if endpoint != "" && os.Getenv("SSHA_NO_UPDATE_CHECK") != "1" {
		app.Updates = &update.Checker{URL: endpoint}
		app.Installer = selfInstaller(endpoint)
		// Without a usable cache directory every check contacts the endpoint.
		if dir, err := os.UserCacheDir(); err == nil {
			app.Updates.CacheFile = filepath.Join(dir, "ssha", "update-check.json")
		}
	}
	err := app.Run(ctx, os.Args[1:])
	if err == nil {
		return 0
	}
	var reported interface{ Reported() bool }
	if !errors.As(err, &reported) || !reported.Reported() {
		fmt.Fprintln(os.Stderr, "ssha:", err)
	}
	return ssha.ExitCode(err)
}
