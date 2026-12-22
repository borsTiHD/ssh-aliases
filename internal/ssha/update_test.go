package ssha

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func TestUpdateCheckEntryPoints(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"version":"v0.2.0","release_url":"https://example.test/release/v0.2.0"}`))
	}))
	defer server.Close()
	for _, tc := range []struct {
		args      []string
		initOptIn bool
		wantCheck bool
	}{
		{[]string{"init", "bash"}, true, true},
		{[]string{"init", "zsh"}, true, true},
		{[]string{"init", "bash"}, false, false},
		{[]string{"init", "zsh"}, false, false},
		{[]string{"--version"}, true, false},
		{[]string{"-v"}, true, false},
		{[]string{"--help"}, true, false},
		{[]string{"list"}, true, false},
		{[]string{"list", "web-1"}, true, false},
		{[]string{"init", "fish"}, true, false},
		{[]string{"../bad"}, true, false},
		{[]string{"host", "extra"}, true, false},
		{nil, true, false},
	} {
		t.Run(fmt.Sprintf("%s/opt-in=%v", strings.Join(tc.args, "_"), tc.initOptIn), func(t *testing.T) {
			var out, stderr bytes.Buffer
			before := calls
			app := App{
				Out: &out, Err: &stderr, Home: t.TempDir(), Version: "v0.1.0",
				Updates:         &update.Checker{URL: server.URL, Client: server.Client()},
				InitUpdateCheck: tc.initOptIn,
			}
			err := app.Run(context.Background(), tc.args)
			isHook := len(tc.args) == 2 && tc.args[0] == "init" && tc.args[1] != "fish"
			if isHook && (err != nil || out.String() != shellHook) {
				t.Fatalf("hook generation: %v, stdout %q", err, &out)
			}
			if isHook && !tc.wantCheck && stderr.Len() != 0 {
				t.Fatalf("hook without opt-in wrote stderr: %q", &stderr)
			}
			if tc.wantCheck {
				if err != nil || calls-before != 1 || out.String() != shellHook ||
					!strings.Contains(stderr.String(), "update available: v0.2.0 (installed: v0.1.0)") {
					t.Fatalf("hook/check: %v, calls %d, stdout %q, stderr %q", err, calls-before, &out, &stderr)
				}
			} else if calls != before {
				t.Fatal("unexpected automatic update request")
			}
		})
	}
}

func TestManualUpdateCheck(t *testing.T) {
	for _, tc := range []struct {
		name        string
		latest      string
		status      int
		version     string
		wantOutput  string
		wantError   string
		wantRequest bool
	}{
		{
			name: "update available", latest: "v0.2.0", version: "v0.1.0",
			wantOutput:  "Update check\n  Manifest URL: %s\n  Installed version: v0.1.0\n  Detected version: v0.2.0\n  Status: update available\n  Release: https://example.test/release\n",
			wantRequest: true,
		},
		{
			name: "up to date", latest: "v0.1.0", version: "v0.1.0",
			wantOutput:  "Update check\n  Manifest URL: %s\n  Installed version: v0.1.0\n  Detected version: v0.1.0\n  Status: up to date\n  Release: https://example.test/release\n",
			wantRequest: true,
		},
		{
			name: "request failure", status: http.StatusServiceUnavailable, version: "v0.1.0",
			wantError: "check for updates from %s: fetch version manifest: HTTP 503", wantRequest: true,
		},
		{
			name: "unconfigured", version: "v0.1.0",
			wantError: "update checking is not configured or is disabled",
		},
		{
			name: "development build", latest: "v0.2.0", version: "dev",
			wantError:   "cannot check updates for an unversioned development build",
			wantRequest: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if tc.status != 0 {
					w.WriteHeader(tc.status)
					return
				}
				_, _ = w.Write([]byte(`{"version":"` + tc.latest + `","release_url":"https://example.test/release"}`))
			}))
			defer server.Close()
			var out bytes.Buffer
			app := App{Out: &out, Version: tc.version}
			if tc.wantRequest {
				app.Updates = &update.Checker{URL: server.URL, Client: server.Client()}
			}
			err := app.Run(context.Background(), []string{"--check-updates"})
			if tc.wantError != "" {
				wantError := strings.Replace(tc.wantError, "%s", server.URL, 1)
				if err == nil || err.Error() != wantError {
					t.Fatalf("got error %v; want %q", err, tc.wantError)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			wantOutput := tc.wantOutput
			if wantOutput != "" {
				wantOutput = strings.Replace(wantOutput, "%s", server.URL, 1)
			}
			if out.String() != wantOutput {
				t.Fatalf("got output %q; want %q", out.String(), wantOutput)
			}
			wantCalls := 0
			if tc.wantRequest && tc.version != "dev" {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatalf("got %d requests; want %d", calls, wantCalls)
			}
		})
	}
}

func TestUpdateCheckDoesNotChangeSSHOrHookResults(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(status)
				w.Write([]byte(`{"version":"v0.2.0","release_url":"https://example.test/release"}`))
			}))
			defer server.Close()
			root := stubEnvironment(t, "web-1")
			for _, stage := range []string{"", "session"} {
				t.Setenv("FAIL_STAGE", stage)
				var out, stderr bytes.Buffer
				before := calls
				progressSeen := false
				app := App{
					In: terminalInput(t), Out: &out, Err: &updateStatusWriter{
						Buffer: &stderr,
						onStatus: func() {
							if calls != before {
								t.Error("update check started before its status message")
							}
							progressSeen = true
						},
					}, Version: "v0.1.0",
					Updates: &update.Checker{URL: server.URL, Client: server.Client()},
				}
				err := app.Run(context.Background(), []string{"web-1"})
				if !progressSeen {
					t.Fatal("missing update check status")
				}
				wantStatus := 0
				if stage == "session" {
					wantStatus = 42
				}
				if ExitCode(err) != wantStatus {
					t.Fatalf("SSH exit code changed: %v; stderr %q", err, &stderr)
				}
				if status != http.StatusOK && !strings.Contains(stderr.String(), "warning: update check failed:") {
					t.Fatalf("update error missing: %s", &stderr)
				}
			}

			if calls != 2 || !strings.Contains(read(t, filepath.Join(root, "calls")), "session\n") {
				t.Fatal("without a cache file each SSH call must check again and still start a session")
			}
			var out, stderr bytes.Buffer
			err := (App{
				Out: &out, Err: &stderr, Version: "v0.1.0",
				Updates:         &update.Checker{URL: server.URL, Client: server.Client()},
				InitUpdateCheck: true,
			}).Run(context.Background(), []string{"init", "bash"})
			if err != nil || out.String() != shellHook {
				t.Fatalf("hook generation changed: %v, %q", err, &out)
			}
			assertNoLocalCache(t, os.Getenv("HOME"))
		})
	}
}

func TestUpdateCheckUsesCache(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(status)
				w.Write([]byte(`{"version":"v0.2.0","release_url":"https://example.test/release"}`))
			}))
			defer server.Close()
			stubEnvironment(t, "web-1")
			checker := &update.Checker{URL: server.URL, Client: server.Client(),
				CacheFile: filepath.Join(t.TempDir(), "ssha", "update-check.json")}
			run := func(args []string, initOptIn bool) (string, string, error) {
				t.Helper()
				var out, stderr bytes.Buffer
				err := (App{
					In: terminalInput(t), Out: &out, Err: &stderr, Version: "v0.1.0",
					Updates: checker, InitUpdateCheck: initOptIn,
				}).Run(context.Background(), args)
				return out.String(), stderr.String(), err
			}
			const hint = "ssha: update available: v0.2.0 (installed: v0.1.0)\nhttps://example.test/release\n"
			const warning = "ssha: warning: update check failed:"

			_, stderr, err := run([]string{"web-1"}, false)
			if err != nil || calls != 1 || !strings.Contains(stderr, "Checking for updates...") ||
				strings.Contains(stderr, hint) != (status == http.StatusOK) || strings.Contains(stderr, warning) == (status == http.StatusOK) {
				t.Fatalf("first connection: %v, calls %d, stderr %q", err, calls, stderr)
			}
			// A cached success repeats the hint; a cached failure stays silent.
			_, stderr, err = run([]string{"web-1"}, false)
			if err != nil || calls != 1 || strings.Contains(stderr, "Checking for updates...") ||
				strings.Contains(stderr, hint) != (status == http.StatusOK) || strings.Contains(stderr, warning) {
				t.Fatalf("cached connection: %v, calls %d, stderr %q", err, calls, stderr)
			}
			out, stderr, err := run([]string{"init", "bash"}, true)
			if err != nil || out != shellHook || calls != 1 || strings.Contains(stderr, hint) != (status == http.StatusOK) {
				t.Fatalf("cached init: %v, calls %d, stdout %q, stderr %q", err, calls, out, stderr)
			}
			out, _, err = run([]string{"--check-updates"}, false)
			if calls != 2 || (err == nil) != (status == http.StatusOK) ||
				status == http.StatusOK && !strings.Contains(out, "Detected version: v0.2.0") {
				t.Fatalf("manual check must bypass the cache: %v, calls %d, stdout %q", err, calls, out)
			}
		})
	}
}

func TestNoUpdateStatusWithoutRequest(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"version":"v0.2.0","release_url":"https://example.test/release"}`))
	}))
	defer server.Close()
	for _, version := range []string{"dev", "v0.1.0"} {
		t.Run(version, func(t *testing.T) {
			stubEnvironment(t, "web-1")
			before := calls
			var out, stderr bytes.Buffer
			err := (App{
				In: terminalInput(t), Out: &out, Err: &stderr, Version: version,
				Updates: &update.Checker{URL: server.URL, Client: server.Client()},
			}).Run(context.Background(), []string{"web-1"})
			if err != nil {
				t.Fatalf("%v: %s", err, &stderr)
			}
			checked := calls != before
			if checked != (version != "dev") ||
				strings.Contains(stderr.String(), "Checking for updates...") != checked {
				t.Fatalf("version %s: request %v, stderr %q", version, checked, &stderr)
			}
		})
	}
}

type updateStatusWriter struct {
	*bytes.Buffer
	onStatus func()
}

func (w *updateStatusWriter) Write(data []byte) (int, error) {
	if string(data) == "ssha: Checking for updates...\n" {
		w.onStatus()
	}
	return w.Buffer.Write(data)
}
