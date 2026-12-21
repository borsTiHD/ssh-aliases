package ssha

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const remoteCache = ".cache/ssh-aliases"

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// uploadScript prepares the private remote cache, removes stale session files
// and lock directories, and stores stdin exclusively as the new session file. A
// partially written or truncated file is removed on failure or signal.
func uploadScript(name string, size int) string {
	return `set -e
umask 077
cache="$HOME/.cache/ssh-aliases"
if [ -L "$cache" ]; then
  echo "ssha: remote cache must not be a symlink" >&2
  exit 1
fi
mkdir -p -- "$cache"
if [ ! -O "$cache" ]; then
  echo "ssha: remote cache is not owned by the current user" >&2
  exit 1
fi
chmod 700 -- "$cache"
# Session files delete themselves when Bash starts, so only leftovers of
# aborted connections get this old. Lock directories stem from older versions.
stale=0
find "$cache" -maxdepth 1 -type f -name 'ssha-v1-*.aliases' -uid "$(id -u)" -mtime +1 \
  -exec rm -f -- {} + </dev/null || stale=1
find "$cache" -maxdepth 1 -type d -name 'ssha-v1-*.aliases.active' -uid "$(id -u)" -mtime +1 \
  -exec rmdir -- {} + </dev/null || stale=1
if [ "$stale" -ne 0 ]; then
  echo "ssha: warning: stale session cleanup failed" >&2
fi
file="$cache/` + name + `"
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
set -C
: > "$file"
trap 'rm -f -- "$file"' EXIT
cat >| "$file"
size=$(wc -c < "$file")
if [ $size -ne ` + strconv.Itoa(size) + ` ]; then
  echo "ssha: incomplete alias upload" >&2
  exit 1
fi
trap - EXIT
`
}

// sessionFile returns the uploaded session file. Its first line deletes the
// file again: Bash reads a --rcfile completely before running it, and the
// session never needs the file afterwards. name contains only safe characters.
func sessionFile(name string, aliases []byte) []byte {
	return append([]byte(`rm -f -- "$HOME/`+remoteCache+`/`+name+`"`+"\n"), aliases...)
}

// sessionScript starts the interactive Bash. The exit trap removes the session
// file only if Bash did not read it, and preserves the session status.
func sessionScript(name string) string {
	return `umask 077
REMOTE_ALIAS_FILE="$HOME/` + remoteCache + `/` + name + `"
cleanup() {
  status=$?
  trap - EXIT HUP INT TERM
  if ! rm -f -- "$REMOTE_ALIAS_FILE"; then
    echo "ssha: warning: remote alias file cleanup failed" >&2
  fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
if [ ! -f "$REMOTE_ALIAS_FILE" ]; then
  echo "ssha: remote alias file missing: $REMOTE_ALIAS_FILE" >&2
  exit 1
fi
bash --rcfile "$REMOTE_ALIAS_FILE" -i
`
}

func (a App) connect(ctx context.Context, configHome, target, host string) error {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		return fmt.Errorf("OpenSSH program ssh is required in PATH: %w", err)
	}
	if err := a.connectionStatus("[1/3] Preparing local aliases..."); err != nil {
		return err
	}
	data, err := buildAliases(configHome, host)
	if err != nil {
		return err
	}
	name := "ssha-v1-" + host + "-" + rand.Text() + ".aliases"
	data = sessionFile(name, data)
	if err := a.connectionStatus("[2/3] Preparing remote cache and uploading aliases (SSH connection)..."); err != nil {
		return err
	}
	// -T keeps "RequestTTY force" in ~/.ssh/config from routing the
	// alias data through a terminal line discipline.
	if err := a.process(ctx, bytes.NewReader(data), ssh, "-T", "-o", "LogLevel=ERROR", target,
		"bash -c "+shellQuote(uploadScript(name, len(data)))); err != nil {
		return fmt.Errorf("upload aliases: %w", err)
	}
	if err := a.connectionStatus("[3/3] Opening interactive SSH session..."); err != nil {
		return err
	}
	if err := a.process(ctx, a.In, ssh, "-t", target, "bash -c "+shellQuote(sessionScript(name))); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return sessionExit{err: exit}
		}
		return fmt.Errorf("SSH session: %w", err)
	}
	return nil
}

// sessionExit carries the interactive session's exit status. The remote shell
// or OpenSSH has already reported any problem, so the CLI only passes it on.
type sessionExit struct {
	err *exec.ExitError
}

func (e sessionExit) Error() string { return "SSH session: " + e.err.Error() }
func (e sessionExit) Unwrap() error { return e.err }
func (sessionExit) Reported() bool  { return true }

func (a App) process(ctx context.Context, stdin io.Reader, program string, args ...string) error {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, a.Out, a.Err
	cmd.Cancel = func() error {
		sig := syscall.SIGTERM
		var cause SignalError
		if errors.As(context.Cause(ctx), &cause) {
			sig = cause.Signal
		}
		return cmd.Process.Signal(sig)
	}
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return SignalError{Signal: status.Signal()}
		}
	}
	return err
}
