package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestVersionComparison(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v1.10.0", "v1.9.9", true},
		{"v2.0.0", "v1.99.99", true},
		{"v1.0.1", "v1.0.0", true},
		{"v1.0.0", "v1.0.0-rc.1", true},
		{"v1.0.0", "v1.0.0-rc.1+build.2", true},
		{"v1.0.0", "v1.0.0", false},
		{"v1.0.0", "v1.0.0+build.2", false},
		{"v1.0.0", "v1.1.0-rc.1", false},
		{"v1.0.0", "v2.0.0", false},
		{"v999999999999999999999.0.0", "v9.0.0", true},
	} {
		t.Run(tc.latest+"/"+tc.current, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("version request must not send credentials")
				}
				if r.Header.Get("Cache-Control") != "no-cache" {
					t.Error("version request must revalidate caches")
				}
				json.NewEncoder(w).Encode(Manifest{Version: tc.latest, ReleaseURL: "https://github.example/release"})
			}))
			defer server.Close()
			got, err := (Checker{URL: server.URL, Client: server.Client()}).Check(context.Background(), tc.current)
			if err != nil || (got.Version != "") != tc.want {
				t.Fatalf("got %+v, %v; want update %v", got, err, tc.want)
			}
		})
	}
}

func TestCheckLatestReportsCurrentVersionAndAvailability(t *testing.T) {
	for _, tc := range []struct {
		name, latest, current string
		wantAvailable         bool
	}{
		{"newer", "v0.2.0", "v0.1.0", true},
		{"same", "v0.1.0", "v0.1.0", false},
		{"installed newer", "v0.1.0", "v0.2.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(Manifest{Version: tc.latest, ReleaseURL: "https://example.test/release"})
			}))
			defer server.Close()
			latest, available, err := (Checker{URL: server.URL, Client: server.Client()}).
				CheckLatest(context.Background(), tc.current)
			if err != nil || latest.Version != tc.latest || available != tc.wantAvailable {
				t.Fatalf("got manifest %+v, available %v, error %v", latest, available, err)
			}
		})
	}
}

func TestUnversionedBuildsDoNotRequestUpdates(t *testing.T) {
	for _, version := range []string{"dev", "(devel)", "", "v01.2.3", "v1.2.3-01", "v1.2.3-rc..1"} {
		got, err := (Checker{URL: "not-a-url"}).Check(context.Background(), version)
		if err != nil || got != (Manifest{}) {
			t.Fatalf("%q: got %+v, %v", version, got, err)
		}
	}
	if got, err := (Checker{}).Check(context.Background(), "v1.0.0"); err != nil || got != (Manifest{}) {
		t.Fatalf("unconfigured checker: %+v, %v", got, err)
	}
}

func TestParseVersion(t *testing.T) {
	for _, version := range []string{"v0.0.0", "v1.2.3", "v1.2.3-rc.1", "v1.2.3-0.20261016120000-abcdef123456", "v1.2.3+build.01"} {
		if _, ok := parseVersion(version); !ok {
			t.Errorf("valid version rejected: %q", version)
		}
	}
	for _, version := range []string{"1.2.3", "v1.2", "v01.2.3", "v1.02.3", "v1.2.03", "v1.2.3-", "v1.2.3-01", "v1.2.3-a..b", "v1.2.3+build..1"} {
		if _, ok := parseVersion(version); ok {
			t.Errorf("invalid version accepted: %q", version)
		}
	}
}

func TestManifestErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"http error", `{}`, http.StatusUnauthorized},
		{"login page", `<html>Sign in</html>`, http.StatusOK},
		{"empty JSON", `{}`, http.StatusOK},
		{"null", `null`, http.StatusOK},
		{"invalid JSON", `{`, http.StatusOK},
		{"trailing JSON", `{} {}`, http.StatusOK},
		{"prerelease", `{"version":"v2.0.0-rc.1","release_url":"https://example.test/release"}`, http.StatusOK},
		{"metadata", `{"version":"v2.0.0+build","release_url":"https://example.test/release"}`, http.StatusOK},
		{"leading zeros", `{"version":"v02.0.0","release_url":"https://example.test/release"}`, http.StatusOK},
		{"unsafe link", `{"version":"v2.0.0","release_url":"javascript:alert(1)"}`, http.StatusOK},
		{"terminal control", "{\"version\":\"v2.0.0\",\"release_url\":\"https://example.test/\\u001b[31m\"}", http.StatusOK},
		{"oversized", strings.Repeat(" ", 16*1024+1), http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			if _, err := (Checker{URL: server.URL, Client: server.Client()}).Check(context.Background(), "v1.0.0"); err == nil {
				t.Fatal("invalid response was accepted")
			}
		})
	}
}

func TestCheckDeadlineAndCancellation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	checker := Checker{URL: server.URL, Client: server.Client()}
	start := time.Now()
	if _, err := checker.Check(context.Background(), "v1.0.0"); err == nil {
		t.Fatal("hung request did not fail")
	}
	if elapsed := time.Since(start); elapsed < checkTimeout || elapsed > checkTimeout+time.Second {
		t.Fatalf("request took %s; expected timeout around %s", elapsed, checkTimeout)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	if _, err := checker.Check(ctx, "v1.0.0"); err == nil {
		t.Fatal("canceled request did not fail")
	}
	if time.Since(start) > time.Second {
		t.Fatal("parent cancellation was not respected")
	}
}

func TestHTTPSAndRedirects(t *testing.T) {
	for _, endpoint := range []string{
		"http://example.test/version.json", "https://user:secret@example.test/version.json",
		"https://example.test/#fragment", "https://example.test/\x1b", "https://",
	} {
		if _, err := (Checker{URL: endpoint}).Check(context.Background(), "v1.0.0"); err == nil {
			t.Fatalf("accepted endpoint %q", endpoint)
		}
	}
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/version.json", http.StatusFound)
		case "/downgrade":
			http.Redirect(w, r, "http://example.test/version.json", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			w.Write([]byte(`{"version":"v2.0.0","release_url":"https://example.test/release"}`))
		}
	}))
	defer server.Close()
	checker := Checker{URL: server.URL + "/redirect", Client: server.Client()}
	if got, err := checker.Check(context.Background(), "v1.0.0"); err != nil || got.Version != "v2.0.0" {
		t.Fatalf("HTTPS redirect: %+v, %v", got, err)
	}
	for _, path := range []string{"/downgrade", "/loop"} {
		checker.URL = server.URL + path
		if _, err := checker.Check(context.Background(), "v1.0.0"); err == nil {
			t.Fatalf("accepted redirect %s", path)
		}
	}
	calls.Store(0)
	var response any
	if _, err := requestJSON(context.Background(), server.Client(), server.URL+"/redirect", http.Header{"Authorization": {"Bearer secret"}}, 1024, &response); err == nil {
		t.Fatal("authenticated redirect accepted")
	}
	if calls.Load() != 1 {
		t.Fatal("authenticated redirect followed")
	}
}
