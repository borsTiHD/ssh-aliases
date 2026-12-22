package ssha

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

const updatedBinary = "#!/bin/sh\necho 'ssha v0.2.0'\n"

// selfUpdateApp returns an app at v0.1.0 whose release server offers v0.2.0
// and whose installed binary is a file in a temporary directory.
func selfUpdateApp(t *testing.T) (app App, out, stderr *bytes.Buffer) {
	t.Helper()
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	if err := writer.WriteHeader(&tar.Header{Name: "ssha", Mode: 0755, Size: int64(len(updatedBinary))}); err != nil {
		t.Fatal(err)
	}
	io.WriteString(writer, updatedBinary)
	writer.Close()
	compressed.Close()
	asset := "ssha_linux_" + runtime.GOARCH + ".tar.gz"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version.json":
			io.WriteString(w, `{"version":"v0.2.0","release_url":"https://example.test/release"}`)
		case "/download/v0.2.0/ssha_SHA256SUMS":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(archive.Bytes()), asset)
		case "/download/v0.2.0/" + asset:
			w.Write(archive.Bytes())
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "ssha")
	put(t, path, "old")
	out, stderr = new(bytes.Buffer), new(bytes.Buffer)
	return App{
		In: strings.NewReader(""), Out: out, Err: stderr, Version: "v0.1.0", Interactive: true,
		Updates:   &update.Checker{URL: server.URL + "/version.json", Client: server.Client()},
		Installer: &update.Installer{ReleasesURL: server.URL, Path: path, Client: server.Client()},
	}, out, stderr
}

func TestCheckUpdatesOffersInstallation(t *testing.T) {
	const prompt = "Install v0.2.0 now? [y/N] "
	for _, tc := range []struct {
		name, answer string
		change       func(*App)
		prompt       bool
		installed    bool
	}{
		{"yes", "y\n", nil, true, true},
		{"full word", " YES \n", nil, true, true},
		{"no", "n\n", nil, true, false},
		{"default", "\n", nil, true, false},
		{"end of input", "", nil, true, false},
		{"not a terminal", "y\n", func(a *App) { a.Interactive = false }, false, false},
		{"up to date", "y\n", func(a *App) { a.Version = "v0.2.0" }, false, false},
		{"self-update unavailable", "y\n", func(a *App) { a.Installer = nil }, false, false},
		{"binary cannot be replaced", "y\n", func(a *App) {
			installer := *a.Installer
			installer.Path = filepath.Dir(installer.Path)
			a.Installer = &installer
		}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, out, stderr := selfUpdateApp(t)
			path := app.Installer.Path
			app.In = strings.NewReader(tc.answer)
			if tc.change != nil {
				tc.change(&app)
			}
			if err := app.Run(context.Background(), []string{"--check-updates"}); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(out.String(), "Update check\n") || strings.Contains(stderr.String(), prompt) != tc.prompt {
				t.Errorf("stdout %q, stderr %q; want prompt %v", out, stderr, tc.prompt)
			}
			if installed := read(t, path) == updatedBinary; installed != tc.installed {
				t.Errorf("installed %v, want %v", installed, tc.installed)
			}
		})
	}
}

func TestCheckUpdatesPromptCanBeInterrupted(t *testing.T) {
	app, _, _ := selfUpdateApp(t)
	input, writer := io.Pipe()
	defer writer.Close()
	app.In = input
	ctx, cancel := context.WithCancelCause(context.Background())
	app.Err = writerFunc(func(data []byte) (int, error) {
		if strings.HasPrefix(string(data), "Install v0.2.0 now?") {
			cancel(SignalError{Signal: syscall.SIGINT})
		}
		return len(data), nil
	})
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, []string{"--check-updates"}) }()
	select {
	case err := <-done:
		if ExitCode(err) != 130 {
			t.Fatalf("got %v; want exit code 130", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("interrupt did not end the prompt")
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(data []byte) (int, error) { return f(data) }

func TestUpdateCommand(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(*App)
		want      string
		wantError string
	}{
		{"update", func(a *App) { a.Interactive = false }, "Updated ssha from v0.1.0 to v0.2.0", ""},
		{"up to date", func(a *App) { a.Version = "v0.2.0" }, "ssha v0.2.0 is up to date", ""},
		{"no downgrade", func(a *App) { a.Version = "v0.3.0-rc.1" }, "ssha v0.3.0-rc.1 is up to date", ""},
		{"disabled", func(a *App) { a.Updates, a.Installer = nil, nil }, "", "is disabled"},
		{"other build", func(a *App) { a.Installer = nil }, "", "only available in release builds"},
		{"failed installation", func(a *App) {
			installer := *a.Installer
			installer.Path = filepath.Dir(installer.Path)
			a.Installer = &installer
		}, "", "v0.1.0 is still installed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, out, _ := selfUpdateApp(t)
			path := app.Installer.Path
			tc.change(&app)
			err := app.Run(context.Background(), []string{"--update"})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got error %v; want %q", err, tc.wantError)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("stdout %q; want %q", out, tc.want)
			}
			if installed := read(t, path) == updatedBinary; installed != (tc.name == "update") {
				t.Errorf("binary replaced: %v", installed)
			}
		})
	}
}

func TestUpdateNoticeNamesUpdateCommand(t *testing.T) {
	app, _, stderr := selfUpdateApp(t)
	app.InitUpdateCheck = true
	if err := app.Run(context.Background(), []string{"init", "bash"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), `Run "ssha --update" to install it.`) || read(t, app.Installer.Path) != "old" {
		t.Fatalf("notice %q must name the command without installing", stderr)
	}
}
