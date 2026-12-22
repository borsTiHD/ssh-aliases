package ssha

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

const installationURL = "https://borstihd.github.io/ssh-aliases/docs/installation.html"

func (a App) latestRelease(ctx context.Context) (update.Manifest, bool, error) {
	if a.Updates == nil {
		return update.Manifest{}, false, errors.New("update checking is not configured or is disabled")
	}
	if a.Version == "dev" {
		return update.Manifest{}, false, errors.New("cannot check updates for an unversioned development build")
	}
	if !a.Updates.Enabled(a.Version) {
		return update.Manifest{}, false, errors.New("update checking is not configured or is disabled")
	}
	manifest, available, err := a.Updates.CheckLatest(ctx, a.Version)
	if ctx.Err() != nil {
		return update.Manifest{}, false, context.Cause(ctx)
	}
	if err != nil {
		return update.Manifest{}, false, fmt.Errorf("check for updates from %s: %w", a.Updates.URL, err)
	}
	return manifest, available, nil
}

// checkUpdates prints the result of a fresh check. In a terminal it also
// offers to install an available update.
func (a App) checkUpdates(ctx context.Context) error {
	manifest, available, err := a.latestRelease(ctx)
	if err != nil {
		return err
	}
	status := "up to date"
	if available {
		status = "update available"
	}
	if _, err := fmt.Fprintf(a.Out, "Update check\n  Manifest URL: %s\n  Installed version: %s\n  Detected version: %s\n  Status: %s\n  Release: %s\n",
		a.Updates.URL, a.Version, manifest.Version, status, manifest.ReleaseURL); err != nil {
		return err
	}
	if !available || !a.Interactive || a.Installer == nil {
		return nil
	}
	if err := a.Installer.Check(); err != nil {
		fmt.Fprintf(a.Err, "ssha: self-update is unavailable: %v\nSee %s\n", err, installationURL)
		return nil
	}
	fmt.Fprintf(a.Err, "Install %s now? [y/N] ", manifest.Version)
	confirmed, err := a.confirm(ctx)
	if err != nil || !confirmed {
		return err
	}
	return a.install(ctx, manifest)
}

// confirm reads one line. The read runs separately, because it would
// otherwise keep Ctrl-C from ending the program.
func (a App) confirm(ctx context.Context) (bool, error) {
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(a.In).ReadString('\n')
		answer <- line
	}()
	select {
	case <-ctx.Done():
		fmt.Fprintln(a.Err)
		return false, context.Cause(ctx)
	case line := <-answer:
		if !strings.HasSuffix(line, "\n") {
			fmt.Fprintln(a.Err)
		}
		line = strings.ToLower(strings.TrimSpace(line))
		return line == "y" || line == "yes", nil
	}
}

func (a App) update(ctx context.Context) error {
	if a.Updates != nil && a.Installer == nil {
		return fmt.Errorf("self-update is only available in release builds without SSHA_UPDATE_URL; see %s", installationURL)
	}
	manifest, available, err := a.latestRelease(ctx)
	if err != nil {
		return err
	}
	if !available {
		_, err := fmt.Fprintf(a.Out, "ssha %s is up to date (latest release: %s)\n", a.Version, manifest.Version)
		return err
	}
	return a.install(ctx, manifest)
}

func (a App) install(ctx context.Context, manifest update.Manifest) error {
	err := a.Installer.Check()
	if err == nil {
		if err := a.connectionStatus("Downloading and verifying " + manifest.Version + "..."); err != nil {
			return err
		}
		err = a.Installer.Install(ctx, manifest.Version)
	}
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return fmt.Errorf("update to %s failed, %s is still installed: %w\nSee %s", manifest.Version, a.Version, err, installationURL)
	}
	_, err = fmt.Fprintf(a.Out, "Updated ssha from %s to %s: %s\nIf you use shell completion, regenerate its script with \"ssha completion bash|zsh\".\n",
		a.Version, manifest.Version, a.Installer.Path)
	return err
}
