package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestExecutableUpdateConfiguration(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("binary sent credentials to the update endpoint")
		}
		w.Write([]byte(`{"version":"v0.2.0","release_url":"https://github.com/owner/ssha/releases/tag/v0.2.0"}`))
	}))
	defer server.Close()
	root := t.TempDir()
	binary := filepath.Join(root, "ssha")
	build := exec.Command("go", "build", "-ldflags=-X main.version=v0.1.0 -X main.updateURL="+server.URL+"/version.json", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cert := filepath.Join(root, "server.crt")
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(cert, data, 0600); err != nil {
		t.Fatal(err)
	}
	var environment []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch key {
		case "SSHA_UPDATE_URL", "SSHA_NO_UPDATE_CHECK", "SSHA_INIT_UPDATE_CHECK", "HOME", "XDG_CACHE_HOME":
			continue
		}
		environment = append(environment, value)
	}
	// run starts "ssha init bash" with update checks opted in and a private
	// home; later entries in env override earlier ones.
	run := func(t *testing.T, env ...string) (string, string, error) {
		t.Helper()
		cmd := exec.Command(binary, "init", "bash")
		cmd.Env = append(append([]string{}, environment...), "SSL_CERT_FILE="+cert, "SSL_CERT_DIR="+root,
			"SSHA_INIT_UPDATE_CHECK=1", "HOME="+t.TempDir(), "XDG_CACHE_HOME="+t.TempDir())
		cmd.Env = append(cmd.Env, env...)
		var out, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &stderr
		err := cmd.Run()
		return out.String(), stderr.String(), err
	}
	for _, tc := range []struct {
		name string
		env  []string
		want bool
	}{
		{"embedded URL", nil, true},
		{"environment URL", []string{"SSHA_UPDATE_URL=" + server.URL + "/override.json"}, true},
		{"disabled wins over opt-in", []string{"SSHA_NO_UPDATE_CHECK=1"}, false},
		{"empty override", []string{"SSHA_UPDATE_URL="}, false},
		{"init without opt-in", []string{"SSHA_INIT_UPDATE_CHECK="}, false},
		{"init with other opt-in value", []string{"SSHA_INIT_UPDATE_CHECK=yes"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls.Load()
			out, stderr, err := run(t, tc.env...)
			if err != nil || !strings.HasPrefix(out, `case "${XDG_CONFIG_HOME-}" in`) {
				t.Fatalf("init: %v, stdout %q, stderr %q", err, out, stderr)
			}
			if (calls.Load()-before == 1) != tc.want || strings.Contains(stderr, "update available") != tc.want {
				t.Fatalf("update check: calls %d, stderr %q; want check %v", calls.Load()-before, stderr, tc.want)
			}
			if !tc.want && stderr != "" {
				t.Fatalf("disabled check wrote stderr: %q", stderr)
			}
		})
	}
	for _, tc := range []struct {
		name      string
		env       func(home, cache string) []string
		cacheFile func(home, cache string) string
	}{
		{"XDG cache home",
			func(home, cache string) []string { return []string{"HOME=" + home, "XDG_CACHE_HOME=" + cache} },
			func(home, cache string) string { return filepath.Join(cache, "ssha/update-check.json") }},
		{"home cache fallback",
			func(home, cache string) []string { return []string{"HOME=" + home, "XDG_CACHE_HOME="} },
			func(home, cache string) string { return filepath.Join(home, ".cache/ssha/update-check.json") }},
		{"relative XDG cache home disables the cache",
			func(home, cache string) []string { return []string{"HOME=" + home, "XDG_CACHE_HOME=relative"} },
			func(home, cache string) string { return "" }},
	} {
		t.Run("cache/"+tc.name, func(t *testing.T) {
			home, cache := t.TempDir(), t.TempDir()
			before := calls.Load()
			for range 2 {
				if _, stderr, err := run(t, tc.env(home, cache)...); err != nil || !strings.Contains(stderr, "update available: v0.2.0") {
					t.Fatalf("init: %v, stderr %q", err, stderr)
				}
			}
			file := tc.cacheFile(home, cache)
			wantCalls := int32(1)
			if file == "" {
				wantCalls = 2
			} else if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 {
				t.Fatalf("cache file %s: %v, %v", file, info, err)
			}
			if got := calls.Load() - before; got != wantCalls {
				t.Fatalf("got %d requests for two runs; want %d", got, wantCalls)
			}
		})
	}
}

// TestExecutableReplacesItself updates a real binary through a symlink from a
// release that contains another real build.
func TestExecutableReplacesItself(t *testing.T) {
	root := t.TempDir()
	var archive bytes.Buffer
	asset := "ssha_linux_" + runtime.GOARCH + ".tar.gz"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest/download/version.json", "/other.json":
			io.WriteString(w, `{"version":"v0.2.0","release_url":"https://example.test/release"}`)
		case "/releases/download/v0.2.0/ssha_SHA256SUMS":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(archive.Bytes()), asset)
		case "/releases/download/v0.2.0/" + asset:
			w.Write(archive.Bytes())
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer server.Close()
	build := func(version, path string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-ldflags=-X main.version="+version+
			" -X main.updateURL="+server.URL+"/releases/latest/download/version.json", "-o", path, ".")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	}
	build("v0.2.0", filepath.Join(root, "new"))
	data, err := os.ReadFile(filepath.Join(root, "new"))
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	if err := writer.WriteHeader(&tar.Header{Name: "ssha", Mode: 0755, Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(writer.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	binary, link := filepath.Join(root, "bin", "ssha"), filepath.Join(root, "link")
	build("v0.1.0", binary)
	if err := os.Symlink(binary, link); err != nil {
		t.Fatal(err)
	}
	cert := filepath.Join(root, "server.crt")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(argument string, env ...string) (string, error) {
		cmd := exec.Command(link, argument)
		for _, value := range os.Environ() {
			if !strings.HasPrefix(value, "SSHA_") {
				cmd.Env = append(cmd.Env, value)
			}
		}
		cmd.Env = append(append(cmd.Env, "SSL_CERT_FILE="+cert, "SSL_CERT_DIR="+root, "XDG_CACHE_HOME="+filepath.Join(root, "cache")), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for _, env := range []string{"SSHA_UPDATE_URL=" + server.URL + "/other.json", "SSHA_NO_UPDATE_CHECK=1"} {
		if out, err := run("--update", env); err == nil {
			t.Fatalf("%s: self-update was allowed: %s", env, out)
		}
	}
	if out, err := run("--version"); err != nil || out != "ssha v0.1.0\n" {
		t.Fatalf("refused update changed the binary: %v, %s", err, out)
	}
	if out, err := run("--update"); err != nil || !strings.Contains(out, "Updated ssha from v0.1.0 to v0.2.0: "+binary) {
		t.Fatalf("update: %v, %s", err, out)
	}
	if out, err := run("--version"); err != nil || out != "ssha v0.2.0\n" {
		t.Fatalf("version after update: %v, %s", err, out)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("update replaced the symlink: %v, %v", info, err)
	}
	if out, err := run("--update"); err != nil || !strings.Contains(out, "is up to date") {
		t.Fatalf("second update: %v, %s", err, out)
	}
}

func TestExecutable(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "ssha")
	build := exec.Command("go", "build", "-ldflags=-X main.version=v0.1.0-test", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	t.Run("version", func(t *testing.T) {
		out, err := exec.Command(binary, "--version").CombinedOutput()
		if err != nil || string(out) != "ssha v0.1.0-test\n" {
			t.Fatalf("version: %v, %s", err, out)
		}
	})
	t.Run("short version", func(t *testing.T) {
		out, err := exec.Command(binary, "-v").CombinedOutput()
		if err != nil || string(out) != "ssha v0.1.0-test\n" {
			t.Fatalf("short version: %v, %s", err, out)
		}
	})
	t.Run("local error on stderr", func(t *testing.T) {
		cmd := exec.Command(binary)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 ||
			stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("status %v, stdout %q, stderr %q", err, &stdout, &stderr)
		}
	})
	t.Run("alias files follow XDG_CONFIG_HOME", func(t *testing.T) {
		home := t.TempDir()
		custom := filepath.Join(t.TempDir(), "config with spaces")
		for dir, alias := range map[string]string{filepath.Join(home, ".config"): "fromdefault", custom: "fromcustom"} {
			if err := os.MkdirAll(filepath.Join(dir, "ssha"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ssha/shared"), []byte("alias "+alias+"='x'\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for value, want := range map[string]string{"": "fromdefault", "relative": "fromdefault", custom: "fromcustom"} {
			cmd := exec.Command(binary, "list", "--json", "web-1")
			cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+value, "SSHA_NO_UPDATE_CHECK=1")
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), `"name":"`+want+`"`) || strings.Count(string(out), `"name":`) != 1 {
				t.Fatalf("XDG_CONFIG_HOME=%q: %v, %s", value, err, out)
			}
		}
	})
	t.Run("session status passes through silently", func(t *testing.T) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		home := filepath.Join(dir, "home")
		for _, path := range []string{bin, home} {
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
		}
		ssh := "#!/bin/sh\nif [ \"$1\" = -t ]; then exit 7; fi\n[ -z \"$FAIL_UPLOAD\" ] || exit 255\ncat >/dev/null\n"
		if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0700); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			failUpload  string
			wantStatus  int
			wantMessage string
		}{
			{"", 7, ""},
			{"1", 255, "ssha: upload aliases: exit status 255\n"},
		} {
			cmd := exec.Command(binary, "host")
			cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME=", "PATH="+bin+":"+os.Getenv("PATH"),
				"FAIL_UPLOAD="+tc.failUpload, "SSHA_NO_UPDATE_CHECK=1")
			var stderr strings.Builder
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != tc.wantStatus {
				t.Fatalf("status %v, want %d; stderr %q", err, tc.wantStatus, &stderr)
			}
			lines := strings.SplitAfter(stderr.String(), "\n")
			last := lines[len(lines)-2]
			if tc.wantMessage == "" && !strings.HasPrefix(last, "ssha: [3/3]") ||
				tc.wantMessage != "" && last != tc.wantMessage {
				t.Fatalf("unexpected final stderr line %q in %q", last, &stderr)
			}
		}
	})
	for _, stage := range []string{"upload", "session"} {
		for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
			t.Run(stage+"/"+sig.String(), func(t *testing.T) {
				dir := t.TempDir()
				bin := filepath.Join(dir, "bin")
				home := filepath.Join(dir, "home")
				for _, path := range []string{bin, home} {
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
				}

				ready := filepath.Join(dir, "ready")
				pidFile := filepath.Join(dir, "child")
				ssh := `#!/bin/bash
set -eu
if { [ "$1" = -T ] && [ "$BLOCK_STAGE" = upload ]; } ||
   { [ "$1" = -t ] && [ "$BLOCK_STAGE" = session ]; }; then
  echo "$$" > "$CHILD_PID_FILE"
  touch "$READY_FILE"
  exec sleep 30
fi
`
				if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0700); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(binary, "host")
				cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME=", "PATH="+bin+":"+os.Getenv("PATH"),
					"BLOCK_STAGE="+stage, "READY_FILE="+ready, "CHILD_PID_FILE="+pidFile)
				// Separate the test child from the test runner's process group.
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				log, err := os.Create(filepath.Join(dir, "stderr"))
				if err != nil {
					t.Fatal(err)
				}
				defer log.Close()
				cmd.Stderr = log
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				waited := false
				defer func() {
					if !waited {
						if data, err := os.ReadFile(pidFile); err == nil {
							if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
								_ = syscall.Kill(pid, syscall.SIGKILL)
							}
						}
						_ = cmd.Process.Kill()
						<-done
					}
				}()
				deadline := time.Now().Add(5 * time.Second)
				for {
					if _, err := os.Stat(ready); err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("child not ready")
					}
					time.Sleep(10 * time.Millisecond)
				}
				if err := cmd.Process.Signal(sig); err != nil {
					t.Fatal(err)
				}
				select {
				case err := <-done:
					waited = true
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 128+int(sig) {
						t.Fatalf("signal status: %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("signal did not terminate ssha")
				}
				if _, err := os.Lstat(filepath.Join(home, ".cache/ssh-aliases")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("local session cache was created: %v", err)
				}
			})
		}
	}
}
