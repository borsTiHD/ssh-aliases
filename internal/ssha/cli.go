package ssha

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

const usage = `Usage:
  ssha <[user@]host>
  ssha -- <[user@]host>
  ssha list [host]
  ssha list --json [host]
  ssha hosts [--plain|--json]
  ssha doctor [--connect] [host]
  ssha init bash|zsh
  ssha completion bash|zsh
  ssha --check-updates
  ssha --help
  ssha -h
  ssha --version
  ssha -v

SSH options belong in ~/.ssh/config; option forwarding is not supported.
Reserved targets (list, hosts, doctor, init, completion) are accessible using "ssha -- <target>".
`

type App struct {
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
	Version string
	Home    string
	// ConfigHome is the raw XDG_CONFIG_HOME value; see configHome.
	ConfigHome string
	Updates    *update.Checker
	// InitUpdateCheck opts "ssha init" into the update check. It is off by
	// default because the hook runs at every shell start.
	InitUpdateCheck bool
}

func (a App) Run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("a target or subcommand is required\n%s", usage)
	}
	switch args[0] {
	case "--help", "-h":
		if len(args) != 1 {
			return errors.New("--help takes no arguments")
		}
		_, err := io.WriteString(a.Out, usage)
		return err
	case "--version", "-v":
		if len(args) != 1 {
			return errors.New("--version takes no arguments")
		}
		_, err := fmt.Fprintln(a.Out, "ssha", a.Version)
		return err
	case "--check-updates":
		if len(args) != 1 {
			return errors.New("--check-updates takes no arguments")
		}
		return a.checkUpdates(ctx)
	case "init":
		if len(args) != 2 || (args[1] != "bash" && args[1] != "zsh") {
			return errors.New("usage: ssha init bash|zsh")
		}
		if a.InitUpdateCheck {
			if err := a.autoCheckUpdate(ctx, false); err != nil {
				return err
			}
		}
		_, err := io.WriteString(a.Out, shellHook)
		return err
	case "list":
		jsonOutput := false
		host := ""
		switch {
		case len(args) == 1:
		case len(args) == 2 && args[1] == "--json":
			jsonOutput = true
		case len(args) == 3 && args[1] == "--json":
			jsonOutput = true
			var err error
			host, err = resolveTarget(args[2])
			if err != nil {
				return err
			}
		case len(args) == 2:
			var err error
			host, err = resolveTarget(args[1])
			if err != nil {
				return err
			}
		default:
			return errors.New("usage: ssha list [--json] [host]")
		}
		configHome, err := a.configHome()
		if err != nil {
			return err
		}
		if jsonOutput {
			return listAliasesJSON(a.Out, configHome, host)
		}
		return listAliases(a.Out, configHome, host)
	case "hosts":
		format := "table"
		if len(args) == 2 && (args[1] == "--plain" || args[1] == "--json") {
			format = args[1][2:]
		} else if len(args) != 1 {
			return errors.New("usage: ssha hosts [--plain|--json]")
		}
		home, err := a.home()
		if err != nil {
			return err
		}
		return listSSHHosts(a.Out, home, format)
	case "completion":
		if len(args) != 2 || (args[1] != "bash" && args[1] != "zsh") {
			return errors.New("usage: ssha completion bash|zsh")
		}
		_, err := io.WriteString(a.Out, completionScript(args[1]))
		return err
	case "doctor":
		return a.doctor(ctx, args[1:])
	case "--":
		args = args[1:]
	}
	if len(args) != 1 {
		return errors.New("expected exactly one SSH target; use ssha --help")
	}
	host, err := resolveTarget(args[0])
	if err != nil {
		return err
	}
	configHome, err := a.configHome()
	if err != nil {
		return err
	}
	if err := a.autoCheckUpdate(ctx, true); err != nil {
		return err
	}
	return a.connect(ctx, configHome, args[0], host)
}

func (a App) connectionStatus(message string) error {
	if _, err := fmt.Fprintln(a.Err, "ssha:", message); err != nil {
		return fmt.Errorf("write connection status: %w", err)
	}
	return nil
}

// autoCheckUpdate reports an available update. It reuses a recent cached
// result and only announces a network check with status set. Check failures
// are warnings; only a failing status write is returned.
func (a App) autoCheckUpdate(ctx context.Context, status bool) error {
	if a.Updates == nil || !a.Updates.Enabled(a.Version) {
		return nil
	}
	manifest, cached := a.Updates.Cached(a.Version)
	if !cached {
		if status {
			if err := a.connectionStatus("Checking for updates..."); err != nil {
				return err
			}
		}
		var err error
		manifest, err = a.Updates.Check(ctx, a.Version)
		if err != nil {
			fmt.Fprintln(a.Err, "ssha: warning: update check failed:", err)
			return nil
		}
	}
	if manifest.Version != "" {
		fmt.Fprintf(a.Err, "ssha: update available: %s (installed: %s)\n%s\n",
			manifest.Version, a.Version, manifest.ReleaseURL)
	}
	return nil
}

func (a App) checkUpdates(ctx context.Context) error {
	if a.Updates == nil {
		return errors.New("update checking is not configured or is disabled")
	}
	if a.Version == "dev" {
		return errors.New("cannot check updates for an unversioned development build")
	}
	if !a.Updates.Enabled(a.Version) {
		return errors.New("update checking is not configured or is disabled")
	}
	manifest, available, err := a.Updates.CheckLatest(ctx, a.Version)
	if err != nil {
		return fmt.Errorf("check for updates from %s: %w", a.Updates.URL, err)
	}
	status := "up to date"
	if available {
		status = "update available"
	}
	_, err = fmt.Fprintf(a.Out, "Update check\n  Manifest URL: %s\n  Installed version: %s\n  Detected version: %s\n  Status: %s\n  Release: %s\n",
		a.Updates.URL, a.Version, manifest.Version, status, manifest.ReleaseURL)
	return err
}

func (a App) home() (string, error) {
	if a.Home != "" {
		return a.Home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return home, nil
}

// configHome returns the XDG config directory holding the ssha alias
// directory. Following XDG, an empty or relative value is ignored.
func (a App) configHome() (string, error) {
	if filepath.IsAbs(a.ConfigHome) {
		return a.ConfigHome, nil
	}
	home, err := a.home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config"), nil
}

// shellHook applies the same XDG_CONFIG_HOME rule as App.configHome.
const shellHook = `case "${XDG_CONFIG_HOME-}" in
  /*) _ssha_config_home=$XDG_CONFIG_HOME ;;
  *) _ssha_config_home=$HOME/.config ;;
esac
if [ -f "$_ssha_config_home/ssha/local" ]; then
  . "$_ssha_config_home/ssha/local"
fi
if [ -f "$_ssha_config_home/ssha/shared" ]; then
  . "$_ssha_config_home/ssha/shared"
fi
unset _ssha_config_home
`

func resolveTarget(target string) (string, error) {
	parts := strings.Split(target, "@")
	if len(parts) > 2 {
		return "", fmt.Errorf("invalid SSH target %q: expected [user@]host", target)
	}
	host := parts[len(parts)-1]
	if !validTargetPart(host, false) || len(parts) == 2 && !validTargetPart(parts[0], true) {
		return "", fmt.Errorf("invalid SSH target %q: use [user@]host with ASCII letters, digits, '.', '_' or '-' (also '+' in users); no paths, options or IPv6 literals", target)
	}
	return host, nil
}

// validTargetPart reports whether value is an acceptable host or, with user
// set, user part of an SSH target. Host-specific alias files must use a name
// accepted here; the shell completions apply the same rule.
func validTargetPart(value string, user bool) bool {
	if value == "" || value[0] == '-' || value == "." || value == ".." {
		return false
	}
	for _, c := range value {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' ||
			(user && c == '+') {
			continue
		}
		return false
	}
	return true
}

type SignalError struct {
	Signal syscall.Signal
}

func (e SignalError) Error() string { return "interrupted by " + e.Signal.String() }

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var sig SignalError
	if errors.As(err, &sig) {
		return 128 + int(sig.Signal)
	}
	var status interface{ ExitCode() int }
	if errors.As(err, &status) {
		return status.ExitCode()
	}
	return 1
}
