package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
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
	}
	endpoint := updateURL
	if value, ok := os.LookupEnv("SSHA_UPDATE_URL"); ok {
		endpoint = value
	}
	if endpoint != "" && os.Getenv("SSHA_NO_UPDATE_CHECK") != "1" {
		app.Updates = &update.Checker{URL: endpoint}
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
