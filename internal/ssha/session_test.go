package ssha

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// sshStub runs the upload command like a remote login shell in REMOTE_HOME,
// so the transfer over stdin is exercised end to end.
const sshStub = `#!/bin/bash
set -eu
if [ "$1" = -T ]; then
  [ "$#" = 5 ] && [ "$2" = -o ] && [ "$3" = LogLevel=ERROR ] && [ "$4" = "$EXPECTED_TARGET" ] || exit 91
  if [ -n "${PROGRESS_FILE:-}" ]; then
    [ "$(tail -n 1 "$PROGRESS_FILE")" = 'ssha: [2/3] Preparing remote cache and uploading aliases (SSH connection)...' ] || exit 90
  fi
  printf 'upload\n' >> "$TEST_ROOT/calls"
  if [ "${BLOCK_STAGE:-}" = upload ]; then
    touch "$TEST_ROOT/ready"
    exec sleep 30
  fi
  if [ "${FAIL_STAGE:-}" = upload ]; then
    echo 'Permission denied (test)' >&2
    exit 255
  fi
  HOME="$REMOTE_HOME" exec sh -c "$5"
elif [ "$1" = -G ]; then
  printf 'controlmaster false\ncontrolpersist no\n'
elif [ "$1" = -t ]; then
  [ "$#" = 3 ] && [ "$2" = "$EXPECTED_TARGET" ] || exit 92
  if [ -n "${PROGRESS_FILE:-}" ]; then
    [ "$(tail -n 1 "$PROGRESS_FILE")" = 'ssha: [3/3] Opening interactive SSH session...' ] || exit 90
  fi
  printf 'session\n' >> "$TEST_ROOT/calls"
  printf '%s' "$3" > "$TEST_ROOT/session-command"
  [ ! -e "$HOME/.cache/ssh-aliases" ] || exit 93
  if [ "${BLOCK_STAGE:-}" = session ]; then
    touch "$TEST_ROOT/ready"
    exec sleep 30
  fi
  if [ "${FAIL_STAGE:-}" = session ]; then exit 42; fi
  printf 'session stdout\n'
  echo 'session stderr' >&2
  read -r input
  [ "$input" = hello ] || exit 94
else
  exit 95
fi
`

func stubEnvironment(t *testing.T, target string) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "bin", "ssh")
	put(t, path, sshStub)
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	put(t, aliasPath(home, "local"), "LOCAL_ONLY")
	put(t, aliasPath(home, "shared"), "alias x='shared'")
	put(t, aliasPath(home, "remote/common"), "alias x='common'")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias x='host'")
	remoteHome := filepath.Join(root, "remote")
	if err := os.Mkdir(remoteHome, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(path)+":"+os.Getenv("PATH"))
	t.Setenv("HOME", home)
	t.Setenv("REMOTE_HOME", remoteHome)
	t.Setenv("TEST_ROOT", root)
	t.Setenv("EXPECTED_TARGET", target)
	t.Setenv("FAIL_STAGE", "")
	t.Setenv("BLOCK_STAGE", "")
	t.Setenv("PROGRESS_FILE", "")
	return root
}

// uploadedFiles returns the session files in the stub's remote cache.
func uploadedFiles(t *testing.T, root string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "remote", remoteCache, "ssha-v1-*.aliases"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertNoLocalCache(t *testing.T, home string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(home, ".cache/ssh-aliases")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("local session cache was created: %v", err)
	}
}

func assertEmptyRemoteCache(t *testing.T, home string) {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(home, remoteCache))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("session files leaked: %v", files)
	}
}

func terminalInput(t *testing.T) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	put(t, path, "hello\n")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func TestConnectionSequence(t *testing.T) {
	for _, stage := range []string{"", "upload", "session"} {
		t.Run("failure_"+stage, func(t *testing.T) {
			root := stubEnvironment(t, "root@web-1")
			t.Setenv("FAIL_STAGE", stage)
			progress, err := os.Create(filepath.Join(root, "progress"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { progress.Close() })
			t.Setenv("PROGRESS_FILE", progress.Name())
			var out, stderr bytes.Buffer
			err = (App{In: terminalInput(t), Out: &out, Err: io.MultiWriter(&stderr, progress)}).Run(
				context.Background(), []string{"root@web-1"})
			wantStatus := map[string]int{"": 0, "upload": 255, "session": 42}[stage]
			if ExitCode(err) != wantStatus {
				t.Fatalf("got %v (%d), stderr %s; want %d", err, ExitCode(err), &stderr, wantStatus)
			}
			var reported interface{ Reported() bool }
			if isReported := errors.As(err, &reported) && reported.Reported(); isReported != (stage == "session") {
				t.Fatalf("error %v reported=%v; only the session status is already reported", err, isReported)
			}
			wantCalls := "upload\n"
			uploaded := uploadedFiles(t, root)
			if stage == "upload" {
				if len(uploaded) != 0 {
					t.Fatalf("failed upload left remote files: %v", uploaded)
				}
			} else {
				if len(uploaded) != 1 {
					t.Fatalf("want one uploaded session file, got %v", uploaded)
				}
				data := read(t, uploaded[0])
				aliases, err := buildAliases(aliasConfig(os.Getenv("HOME")), "web-1")
				want := sessionFile(filepath.Base(uploaded[0]), aliases)
				if err != nil || data != string(want) || strings.Contains(data, "LOCAL_ONLY") ||
					!strings.Contains(data, "alias x='host'") ||
					!strings.HasPrefix(data, `rm -f -- "$HOME/.cache/ssh-aliases/`+filepath.Base(uploaded[0])+`"`+"\n") {
					t.Fatalf("uploaded %q; wanted %q, %v", data, want, err)
				}
				info, err := os.Stat(uploaded[0])
				if err != nil || info.Mode().Perm() != 0600 || !strings.HasPrefix(filepath.Base(uploaded[0]), "ssha-v1-web-1-") {
					t.Fatalf("uploaded file %s: %v, %v", uploaded[0], info, err)
				}
				cache, err := os.Stat(filepath.Dir(uploaded[0]))
				if err != nil || cache.Mode().Perm() != 0700 {
					t.Fatalf("remote cache: %v, %v", cache, err)
				}
				wantCalls += "session\n"
				command := read(t, filepath.Join(root, "session-command"))
				if !strings.Contains(command, `bash --rcfile "$REMOTE_ALIAS_FILE" -i`) ||
					!strings.Contains(command, "/"+filepath.Base(uploaded[0])+`"`) {
					t.Fatalf("session command does not use the uploaded file: %s", command)
				}
			}
			if got := read(t, filepath.Join(root, "calls")); got != wantCalls {
				t.Fatalf("calls %q, want %q", got, wantCalls)
			}
			wantStderr := "ssha: [1/3] Preparing local aliases...\n" +
				"ssha: [2/3] Preparing remote cache and uploading aliases (SSH connection)...\n"
			if stage == "upload" {
				wantStderr += "Permission denied (test)\n"
			} else {
				wantStderr += "ssha: [3/3] Opening interactive SSH session...\n"
				if stage == "" {
					wantStderr += "session stderr\n"
				}
			}
			if stderr.String() != wantStderr {
				t.Fatalf("stderr %q, want %q", &stderr, wantStderr)
			}
			if stage == "" && out.String() != "session stdout\n" {
				t.Fatalf("lost streams: stdout %q, stderr %q", &out, &stderr)
			}
			assertNoLocalCache(t, os.Getenv("HOME"))
		})
	}
}

type failingStatusWriter struct {
	remaining int
}

func (w *failingStatusWriter) Write(data []byte) (int, error) {
	if w.remaining == 0 {
		return 0, io.ErrClosedPipe
	}
	w.remaining--
	return len(data), nil
}

func TestConnectionStatusWriteFailure(t *testing.T) {
	for stage := 1; stage <= 3; stage++ {
		t.Run(fmt.Sprint(stage), func(t *testing.T) {
			root := stubEnvironment(t, "web-1")
			var out bytes.Buffer
			err := (App{
				In: terminalInput(t), Out: &out,
				Err: &failingStatusWriter{remaining: stage - 1},
			}).Run(context.Background(), []string{"web-1"})
			if !errors.Is(err, io.ErrClosedPipe) || !strings.Contains(err.Error(), "write connection status") {
				t.Fatalf("lost status write error: %v", err)
			}
			calls, readErr := os.ReadFile(filepath.Join(root, "calls"))
			if stage <= 2 {
				if !errors.Is(readErr, os.ErrNotExist) {
					t.Fatalf("unexpected process calls: %q, %v", calls, readErr)
				}
			} else if readErr != nil || string(calls) != "upload\n" {
				t.Fatalf("calls %q, %v; want upload only", calls, readErr)
			}
			assertNoLocalCache(t, os.Getenv("HOME"))
		})
	}
}

func TestReservedTarget(t *testing.T) {
	for _, target := range []string{"list", "hosts", "doctor", "init", "completion"} {
		t.Run(target, func(t *testing.T) {
			root := stubEnvironment(t, target)
			var out, stderr bytes.Buffer
			err := (App{In: terminalInput(t), Out: &out, Err: &stderr}).Run(
				context.Background(), []string{"--", target})
			if err != nil {
				t.Fatalf("%v: %s", err, &stderr)
			}
			if got := read(t, filepath.Join(root, "calls")); got != "upload\nsession\n" {
				t.Fatalf("calls %q", got)
			}
		})
	}
	if !strings.Contains(usage, "Reserved targets (list, hosts, doctor, init, completion)") {
		t.Fatal("usage does not list every reserved target")
	}
}

func TestMissingPrograms(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := (App{Home: t.TempDir()}).Run(context.Background(), []string{"host"})
	if err == nil || !strings.Contains(err.Error(), "ssh is required") {
		t.Fatalf("got %v", err)
	}
}

func TestDoctorDoesNotCreateCacheOrStartNetwork(t *testing.T) {
	root := stubEnvironment(t, "web-1")
	home := os.Getenv("HOME")
	var out, stderr bytes.Buffer
	err := (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, &stderr)
	}
	if out.Len() != 0 {
		t.Fatalf("diagnostic output went to stdout: %q", out.String())
	}
	if _, err := os.Lstat(filepath.Join(home, ".cache", "ssh-aliases")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("doctor changed cache state: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "calls")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("doctor started a network program: %v", err)
	}
}

func TestDoctorConnectionProbeIsNonInteractiveAndOptIn(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(bin, "ssh"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TEST_ROOT/ssh-args\"\nexit \"${PROBE_STATUS:-0}\"\n")
	if err := os.Chmod(filepath.Join(bin, "ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_ROOT", root)
	t.Setenv("PROBE_STATUS", "0")
	var stderr bytes.Buffer
	err := (App{Home: t.TempDir(), Err: &stderr}).Run(context.Background(), []string{"doctor", "--connect", "root@web-1"})
	if err != nil {
		t.Fatalf("connection probe failed: %v\n%s", err, &stderr)
	}
	want := "-T\n-o\nLogLevel=ERROR\nroot@web-1\nbash --noprofile --norc -c true\n"
	if got := read(t, filepath.Join(root, "ssh-args")); got != want {
		t.Fatalf("probe arguments %q, want %q", got, want)
	}
	t.Setenv("PROBE_STATUS", "19")
	err = (App{Home: t.TempDir(), Err: &stderr}).Run(context.Background(), []string{"doctor", "--connect", "web-1"})
	if err == nil || ExitCode(err) != 1 || !strings.Contains(stderr.String(), "connection probe") {
		t.Fatalf("failed probe status was lost: %v\n%s", err, &stderr)
	}
}

// TestSSHTerminalAllocation pins the TTY options of both SSH calls: the upload
// must never get a terminal, the interactive session must always request one.
func TestSSHTerminalAllocation(t *testing.T) {
	root := stubEnvironment(t, "root@web-1")
	put(t, filepath.Join(root, "bin/ssh"), `#!/bin/sh
# Record all options and the target, but not the remote command.
n=$(($# - 1))
for arg do
  [ "$n" -gt 0 ] && printf '%s ' "$arg" >> "$TEST_ROOT/ssh-calls"
  n=$((n - 1))
done
printf '\n' >> "$TEST_ROOT/ssh-calls"
cat >/dev/null
`)
	err := (App{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard}).Run(
		context.Background(), []string{"root@web-1"})
	if err != nil {
		t.Fatal(err)
	}
	want := "-T -o LogLevel=ERROR root@web-1 \n-t root@web-1 \n"
	if got := read(t, filepath.Join(root, "ssh-calls")); got != want {
		t.Fatalf("SSH calls %q, want %q", got, want)
	}
}

func TestParallelSessions(t *testing.T) {
	root := stubEnvironment(t, "web-1")
	// Each upload remains pending until both independently named files exist.
	put(t, filepath.Join(root, "bin/ssh"), `#!/bin/bash
set -eu
[ "$1" = -T ] || exit 95
printf '%s\n' "$5" | grep -o 'ssha-v1-[A-Za-z0-9._-]*\.aliases' >> "$TEST_ROOT/uploads"
for ((i=0; i<500; i++)); do
  if [ "$(wc -l < "$TEST_ROOT/uploads")" = 2 ]; then exit 23; fi
  sleep .01
done
exit 90
`)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			var out, stderr bytes.Buffer
			err := (App{In: strings.NewReader("hello\n"), Out: &out, Err: &stderr}).Run(
				context.Background(), []string{"web-1"})
			if ExitCode(err) != 23 {
				t.Errorf("parallel session: %v, %s", err, &stderr)
			}
		})
	}
	wg.Wait()
	names := strings.Fields(read(t, filepath.Join(root, "uploads")))
	if len(names) != 2 || names[0] == names[1] {
		t.Fatalf("files are not unique: %v", names)
	}
	assertNoLocalCache(t, os.Getenv("HOME"))
}

func runBash(t *testing.T, home, script string) (string, error) {
	t.Helper()
	return runBashInput(t, home, script, "")
}

func runBashInput(t *testing.T, home, script, input string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestRemoteUpload(t *testing.T) {
	home := t.TempDir()
	cache := filepath.Join(home, remoteCache)
	old := time.Now().Add(-72 * time.Hour)
	for _, name := range []string{"ssha-v1-old.aliases", "ssha-v1-locked.aliases", "ssha-v1-fresh.aliases", "unrelated.aliases"} {
		path := filepath.Join(cache, name)
		put(t, path, "content")
		if name != "ssha-v1-fresh.aliases" {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Lock directories of older ssha versions are removed once they are stale.
	for _, name := range []string{"ssha-v1-locked.aliases.active", "ssha-v1-recent.aliases.active", "unrelated.active"} {
		path := filepath.Join(cache, name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if name != "ssha-v1-recent.aliases.active" {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Chmod(cache, 0755); err != nil {
		t.Fatal(err)
	}
	const name = "ssha-v1-web-1-new.aliases"
	if out, err := runBashInput(t, home, uploadScript(name, len("alias x='new'\n")), "alias x='new'\n"); err != nil || out != "" {
		t.Fatalf("upload: %v, %s", err, out)
	}
	if got := read(t, filepath.Join(cache, name)); got != "alias x='new'\n" {
		t.Fatalf("uploaded content %q", got)
	}
	for path, want := range map[string]os.FileMode{cache: 0700, filepath.Join(cache, name): 0600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Fatalf("mode of %s: %v, %v; want %04o", path, info, err, want)
		}
	}
	for _, name := range []string{"ssha-v1-old.aliases", "ssha-v1-locked.aliases", "ssha-v1-locked.aliases.active"} {
		if _, err := os.Lstat(filepath.Join(cache, name)); !os.IsNotExist(err) {
			t.Fatalf("stale entry %s not removed: %v", name, err)
		}
	}
	for _, name := range []string{"ssha-v1-fresh.aliases", "ssha-v1-recent.aliases.active", "unrelated.aliases", "unrelated.active"} {
		if _, err := os.Stat(filepath.Join(cache, name)); err != nil {
			t.Fatalf("removed protected entry %s: %v", name, err)
		}
	}

	// An existing name is never overwritten or removed.
	if out, err := runBashInput(t, home, uploadScript("ssha-v1-fresh.aliases", 12), "replacement\n"); err == nil || out == "" {
		t.Fatalf("existing session file overwritten: %v, %s", err, out)
	}
	if got := read(t, filepath.Join(cache, "ssha-v1-fresh.aliases")); got != "content" {
		t.Fatalf("existing session file changed: %q", got)
	}

	// A truncated transfer is rejected and leaves no session file.
	out, err := runBashInput(t, home, uploadScript("ssha-v1-web-1-short.aliases", 100), "alias x='short'\n")
	if ExitCode(err) != 1 || !strings.Contains(out, "incomplete alias upload") {
		t.Fatalf("truncated transfer accepted: %v, %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(cache, "ssha-v1-web-1-short.aliases")); !os.IsNotExist(err) {
		t.Fatalf("truncated session file left behind: %v", err)
	}

	// A failed transfer leaves no partial session file.
	bin := t.TempDir()
	put(t, filepath.Join(bin, "cat"), "#!/bin/bash\nprintf partial\nexit 7\n")
	if err := os.Chmod(filepath.Join(bin, "cat"), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", uploadScript("ssha-v1-web-1-partial.aliases", 7))
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); ExitCode(err) != 7 {
		t.Fatalf("failed transfer status: %v, %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(cache, "ssha-v1-web-1-partial.aliases")); !os.IsNotExist(err) {
		t.Fatalf("partial session file left behind: %v", err)
	}

	// A necessary preparation error must not be hidden by best-effort cleanup.
	blocked := t.TempDir()
	put(t, filepath.Join(blocked, remoteCache), "not a directory")
	if out, err := runBash(t, blocked, uploadScript(name, 0)); err == nil || out == "" {
		t.Fatalf("preparation error hidden: %v, %s", err, out)
	}
}

func TestRemoteStaleCleanupWarning(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "find"), "#!/bin/bash\necho 'find failed (test)' >&2\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "find"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	out, err := runBash(t, home, uploadScript("ssha-v1-web-1-warning.aliases", 0))
	if err != nil || !strings.Contains(out, "warning: stale session cleanup failed") {
		t.Fatalf("cleanup is not best effort with visible warnings: %v, %s", err, out)
	}

	// A lock directory that cannot be removed only causes the warning.
	home = t.TempDir()
	lock := filepath.Join(home, remoteCache, "ssha-v1-web-1-old.aliases.active")
	put(t, filepath.Join(lock, "unexpected"), "")
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.TrimPrefix(os.Getenv("PATH"), bin+":"))
	out, err = runBashInput(t, home, uploadScript("ssha-v1-web-1-new.aliases", 3), "new")
	if err != nil || !strings.Contains(out, "warning: stale session cleanup failed") ||
		read(t, filepath.Join(home, remoteCache, "ssha-v1-web-1-new.aliases")) != "new" {
		t.Fatalf("failed lock cleanup blocked the upload: %v, %s", err, out)
	}
}

func TestRemoteSession(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			home := t.TempDir()
			name := "ssha-v1-web-1-test.aliases"
			path := filepath.Join(home, remoteCache, name)
			if !missing {
				data, err := buildAliases(home, "web-1")
				if err != nil {
					t.Fatal(err)
				}
				put(t, path, string(sessionFile(name, data))+"exit 42\n")
			} else if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			out, err := runBash(t, home, sessionScript(name))
			want := 42
			if missing {
				want = 1
			}
			if ExitCode(err) != want {
				t.Fatalf("remote status: %v, %s", err, out)
			}
			assertEmptyRemoteCache(t, home)
		})
	}
}

func TestRemoteAliasExecutionOrder(t *testing.T) {
	home := filepath.Join(t.TempDir(), "remote home with ' quotes")
	put(t, filepath.Join(home, ".bashrc"), "ORDER=bashrc\nalias x='bashrc'\n")
	put(t, aliasPath(home, "local"), "exit 99\n")
	put(t, aliasPath(home, "shared"), "ORDER=\"$ORDER,shared\"\nalias x='shared'")
	put(t, aliasPath(home, "remote/common"), "ORDER=\"$ORDER,common\"\nalias x='common'")
	put(t, aliasPath(home, "remote/hosts/web-1"), "ORDER=\"$ORDER,host\"\nalias x='host'")
	data, err := buildAliases(aliasConfig(home), "web-1")
	if err != nil {
		t.Fatal(err)
	}
	name := "ssha-v1-web-1-order.aliases"
	put(t, filepath.Join(home, remoteCache, name),
		string(sessionFile(name, data))+"printf 'ORDER=%s\\n' \"$ORDER\"\nalias x\nexit 19\n")
	out, err := runBash(t, home, sessionScript(name))
	if ExitCode(err) != 19 || !strings.Contains(out, "ORDER=bashrc,shared,common,host\n") ||
		!strings.Contains(out, "alias x='host'") {
		t.Fatalf("execution order: %v, %s", err, out)
	}
	assertEmptyRemoteCache(t, home)
}

func TestRemoteSessionFileIsRemovedAtStartup(t *testing.T) {
	home := filepath.Join(t.TempDir(), "remote home with ' quotes")
	cache := filepath.Join(home, remoteCache)
	put(t, aliasPath(home, "shared"), "alias early='early'\n")
	data, err := buildAliases(aliasConfig(home), "web-1")
	if err != nil {
		t.Fatal(err)
	}
	// Content far beyond common buffer sizes: Bash must read the whole
	// --rcfile before its first line deletes it.
	padding := strings.Repeat("# "+strings.Repeat("-", 98)+"\n", 5000)
	name := "ssha-v1-web-1-startup.aliases"
	put(t, filepath.Join(cache, name), string(sessionFile(name, data))+padding+
		"alias late='late'\nalias early late\nls -A \"$HOME/.cache/ssh-aliases\"\necho listed\nexit 23\n")
	out, err := runBash(t, home, sessionScript(name))
	if ExitCode(err) != 23 || !strings.Contains(out, "alias early='early'\nalias late='late'\n") {
		t.Fatalf("session after self-removal: %v, %s", err, out)
	}
	// ls ran inside the session: the cache held neither the file nor a lock.
	if !strings.HasSuffix(out, "alias late='late'\nlisted\n") {
		t.Fatalf("session file or lock existed during the session:\n%s", out)
	}
	assertEmptyRemoteCache(t, home)
}

func TestRemoteSignalCleanup(t *testing.T) {
	for name, code := range map[string]int{"HUP": 129, "INT": 130, "TERM": 143} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			file := "ssha-v1-web-1-signal.aliases"
			put(t, filepath.Join(home, remoteCache, file), "kill -"+name+" \"$PPID\"\nexit 42\n")
			out, err := runBash(t, home, sessionScript(file))
			if ExitCode(err) != code {
				t.Fatalf("remote signal status: %v, %s", err, out)
			}
			assertEmptyRemoteCache(t, home)
		})
	}
}

func TestRemoteCleanupPreservesFailure(t *testing.T) {
	home := t.TempDir()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "rm"), "#!/bin/bash\nexit 3\n")
	if err := os.Chmod(filepath.Join(bin, "rm"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	name := "ssha-v1-web-1-failure.aliases"
	put(t, filepath.Join(home, remoteCache, name), "exit 42\n")
	out, err := runBash(t, home, sessionScript(name))
	if ExitCode(err) != 42 || !strings.Contains(out, "warning: remote alias file cleanup failed") {
		t.Fatalf("cleanup lost primary failure: %v, %s", err, out)
	}
}

func TestShellQuoting(t *testing.T) {
	value := "spaces ' quotes \"$HOME\" ; $(exit 5)\nnew line"
	out, err := runBash(t, t.TempDir(), "printf %s "+shellQuote(value))
	if err != nil || out != value {
		t.Fatalf("quote: %q, %v", out, err)
	}
}

func TestShellHooks(t *testing.T) {
	var environment []string
	for _, value := range os.Environ() {
		if key, _, _ := strings.Cut(value, "="); key != "HOME" && key != "XDG_CONFIG_HOME" {
			environment = append(environment, value)
		}
	}
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s unavailable: %v", shell, err)
			}
			home := filepath.Join(t.TempDir(), "home with ' spaces")
			put(t, aliasPath(home, "local"), "alias x='local' onlylocal='local'\n")
			put(t, aliasPath(home, "shared"), "alias x='shared'\n")
			for _, legacy := range []string{".aliases.local", ".aliases"} {
				put(t, filepath.Join(home, legacy), "alias legacy='legacy'\n")
			}
			custom := filepath.Join(t.TempDir(), "config with ' spaces")
			put(t, filepath.Join(custom, "ssha/shared"), "alias x='custom'\n")
			working := t.TempDir()
			put(t, filepath.Join(working, "relative/ssha/shared"), "alias x='relative'\n")
			var hook bytes.Buffer
			if err := (App{Out: &hook}).Run(context.Background(), []string{"init", shell}); err != nil {
				t.Fatal(err)
			}
			const probe = `alias x; alias onlylocal 2>/dev/null; alias legacy 2>/dev/null; echo "leaked=${_ssha_config_home-}"`
			for _, tc := range []struct {
				name string
				env  []string
				want []string
			}{
				{"unset", nil, []string{"shared", "onlylocal"}},
				{"empty", []string{"XDG_CONFIG_HOME="}, []string{"shared", "onlylocal"}},
				{"relative", []string{"XDG_CONFIG_HOME=relative"}, []string{"shared", "onlylocal"}},
				{"absolute", []string{"XDG_CONFIG_HOME=" + custom}, []string{"custom"}},
				{"absolute missing", []string{"XDG_CONFIG_HOME=" + filepath.Join(custom, "missing")}, nil},
			} {
				t.Run(tc.name, func(t *testing.T) {
					cmd := exec.Command(path, "-f", "-c", hook.String()+probe)
					cmd.Dir = working
					cmd.Env = append(append(append([]string{}, environment...), "HOME="+home), tc.env...)
					out, _ := cmd.CombinedOutput()
					text := string(out)
					if strings.Contains(text, "legacy") || strings.Contains(text, "relative") || !strings.HasSuffix(text, "leaked=\n") {
						t.Fatalf("hook loaded legacy or relative files or leaked its variable:\n%s", text)
					}
					for _, value := range []string{"local", "shared", "custom"} {
						want := slices.Contains(tc.want, value)
						if got := strings.Contains(text, "x="+value) || strings.Contains(text, "x='"+value+"'"); got != want {
							t.Fatalf("x=%s: got %v, want %v\n%s", value, got, want, text)
						}
					}
					if strings.Contains(text, "onlylocal=") != slices.Contains(tc.want, "onlylocal") {
						t.Fatalf("local file handling:\n%s", text)
					}
				})
			}
			cmd := exec.Command(path, "-f", "-c", hook.String())
			cmd.Env = append(append([]string{}, environment...), "HOME="+t.TempDir())
			if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
				t.Fatalf("empty hook: %v, %s", err, out)
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	if ExitCode(nil) != 0 || ExitCode(errors.New("local error")) != 1 ||
		ExitCode(fmt.Errorf("wrapped: %w", SignalError{Signal: syscall.SIGTERM})) != 143 {
		t.Fatal("incorrect local or signal exit codes")
	}
}
