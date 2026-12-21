package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

const testRepository = "owner/ssha"

// setGitHubEnv points the GitHub API and release downloads at a test server.
func setGitHubEnv(t *testing.T, serverURL, token string) {
	t.Helper()
	t.Setenv("GITHUB_API_URL", serverURL)
	t.Setenv("GITHUB_SERVER_URL", serverURL)
	t.Setenv("GITHUB_REPOSITORY", testRepository)
	t.Setenv("GITHUB_TOKEN", token)
}

// releaseList renders a GitHub releases API response. Tags with a hyphen are
// marked as prereleases, like the release workflow does.
func releaseList(serverURL string, tags ...string) string {
	items := make([]string, len(tags))
	for i, tag := range tags {
		items[i] = fmt.Sprintf(`{"tag_name":%q,"prerelease":%t,"published_at":"2026-01-01T00:00:00Z","html_url":"%s/%s/releases/tag/%s"}`,
			tag, strings.Contains(tag, "-"), serverURL, testRepository, tag)
	}
	return "[" + strings.Join(items, ",") + "]"
}

func serveReleaseFiles(w http.ResponseWriter, r *http.Request, version string) bool {
	if !strings.HasPrefix(r.URL.Path, "/"+testRepository+"/releases/download/"+version+"/") {
		return false
	}
	if r.Header.Get("Authorization") != "" {
		http.Error(w, "release assets must be downloaded without credentials", http.StatusBadRequest)
		return true
	}
	files := (update.Manifest{Version: version}).Files()
	amd64 := []byte("fixture " + files.AMD64)
	arm64 := []byte("fixture " + files.ARM64)
	switch {
	case strings.HasSuffix(r.URL.Path, "/"+files.Checksums):
		fmt.Fprintf(w, "%x  %s\n%x  %s\n", sha256.Sum256(amd64), files.AMD64, sha256.Sum256(arm64), files.ARM64)
	case strings.HasSuffix(r.URL.Path, "/"+files.AMD64):
		w.Write(amd64)
	case strings.HasSuffix(r.URL.Path, "/"+files.ARM64):
		w.Write(arm64)
	default:
		http.NotFound(w, r)
	}
	return true
}

func TestPagesOutputContainsVerifiedDownloadsAndPublicMetadata(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveReleaseFiles(w, r, "v0.2.0") {
			return
		}
		w.Write([]byte(releaseList(server.URL, "v0.2.0", "v99.0.0-rc.1")))
	}))
	defer server.Close()
	previous := http.DefaultClient
	http.DefaultClient = server.Client()
	defer func() { http.DefaultClient = previous }()
	t.Chdir(t.TempDir())
	setGitHubEnv(t, server.URL, "secret-token-must-not-be-published")
	t.Setenv("SSHA_UPDATE_URL", "https://pages.example/version.json")
	prepareDocsArtifact(t, "v0.2.0", "https://pages.example")
	if err := run(); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir("public")
	if err != nil || len(files) != 5 {
		t.Fatalf("Pages files: %v, %v", files, err)
	}
	data, err := os.ReadFile("public/version.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]string
	if err := json.Unmarshal(data, &manifest); err != nil || len(manifest) != 2 ||
		manifest["version"] != "v0.2.0" || manifest["release_url"] != server.URL+"/owner/ssha/releases/tag/v0.2.0" ||
		strings.Contains(string(data), "secret-token") {
		t.Fatalf("unexpected public metadata: %s, %v", data, err)
	}
	if data, err := os.ReadFile("public/index.html"); err != nil || !strings.Contains(string(data), "version.json") {
		t.Fatalf("Pages index: %s, %v", data, err)
	}
	if data, err := os.ReadFile("public/docs/index.html"); err != nil || !strings.Contains(string(data), "Documentation v0.2.0") {
		t.Fatalf("Pages documentation: %s, %v", data, err)
	}
	if _, err := os.Stat("public/docs.json"); !os.IsNotExist(err) {
		t.Fatal("private documentation provenance must not be published")
	}
	if data, err := os.ReadFile("public/install.sh"); err != nil ||
		!strings.HasPrefix(string(data), "#!/bin/sh\n") ||
		!strings.Contains(string(data), "VERSION=v0.2.0") ||
		!strings.Contains(string(data), "DOWNLOAD_BASE='https://pages.example/downloads'") ||
		strings.Contains(string(data), "secret-token") {
		t.Fatalf("public installer: %s, %v", data, err)
	}
	downloads, err := os.ReadDir("public/downloads")
	if err != nil || len(downloads) != 3 {
		t.Fatalf("public release downloads: %v, %v", downloads, err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		name := "ssha_v0.2.0_linux_" + arch + ".tar.gz"
		if data, err := os.ReadFile("public/downloads/" + name); err != nil || string(data) != "fixture "+name {
			t.Fatalf("archive %s: %q, %v", name, data, err)
		}
	}
}

func TestPagesFailureDoesNotPublish(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GITHUB_REPOSITORY", "")
	if err := run(); err == nil {
		t.Fatal("missing CI configuration was ignored")
	}
	if _, err := os.Stat("public"); !os.IsNotExist(err) {
		t.Fatalf("Pages files created despite failed release lookup: %v", err)
	}
}

func TestPagesBootstrap(t *testing.T) {
	for _, tc := range []struct {
		name, body, version string
		status              int
		wantError           bool
	}{
		{"first deployment", `[]`, "", http.StatusOK, false},
		{"prereleases only", "", "", http.StatusOK, false},
		{"existing stable release", "", "v0.10.0", http.StatusOK, true},
		{"API failure", `{}`, "", http.StatusUnauthorized, true},
		{"invalid JSON", `<html>Sign in</html>`, "", http.StatusOK, true},
		{"null response", `null`, "", http.StatusOK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.version != "" && serveReleaseFiles(w, r, tc.version) {
					return
				}
				if r.Header.Get("Authorization") != "Bearer bootstrap-token" {
					t.Error("bootstrap must authenticate API requests with GITHUB_TOKEN")
				}
				body := tc.body
				switch tc.name {
				case "prereleases only":
					body = releaseList(server.URL, "v1.0.0-rc.1")
				case "existing stable release":
					body = releaseList(server.URL, "v0.1.0", "v0.10.0", "v0.9.0")
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(body))
			}))
			defer server.Close()
			previous := http.DefaultClient
			http.DefaultClient = server.Client()
			defer func() { http.DefaultClient = previous }()
			t.Chdir(t.TempDir())
			setGitHubEnv(t, server.URL, "bootstrap-token")
			t.Setenv("SSHA_UPDATE_URL", "")
			t.Setenv("SSHA_PAGES_URL", "https://pages.example/ssha")
			t.Setenv("GITHUB_REF_TYPE", "branch")
			t.Setenv("GITHUB_REF_NAME", "main")
			err := run("--bootstrap")
			if (err != nil) != tc.wantError {
				t.Fatalf("bootstrap error: %v; want error %v", err, tc.wantError)
			}
			if tc.wantError {
				if _, err := os.Stat("public"); !os.IsNotExist(err) {
					t.Fatalf("API error must not produce deployable Pages files: %v", err)
				}
				return
			}
			data, err := os.ReadFile("public/index.html")
			if err != nil || len(data) == 0 || strings.Contains(string(data), "bootstrap-token") {
				t.Fatalf("bootstrap index: %s, %v", data, err)
			}
			data, err = os.ReadFile("public/version.json")
			if tc.version == "" {
				if _, err := os.Stat("public/install.sh"); !os.IsNotExist(err) {
					t.Fatalf("bootstrap must not publish an installer without a release: %v", err)
				}
				if !os.IsNotExist(err) {
					t.Fatalf("bootstrap must not invent a version: %s, %v", data, err)
				}
				return
			}
		})
	}
}

func TestPagesDownloadFailureDoesNotPublish(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/owner/ssha/releases" {
			w.Write([]byte(releaseList(server.URL, "v0.2.0")))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	previous := http.DefaultClient
	http.DefaultClient = server.Client()
	defer func() { http.DefaultClient = previous }()
	t.Chdir(t.TempDir())
	setGitHubEnv(t, server.URL, "test-token")
	t.Setenv("SSHA_UPDATE_URL", "https://pages.example/version.json")
	prepareDocsArtifact(t, "v0.2.0", "https://pages.example")
	if err := run(); err == nil || !strings.Contains(err.Error(), "download checksums") {
		t.Fatalf("missing release assets must fail the publication: %v", err)
	}
	for _, path := range []string{"public/index.html", "public/version.json", "public/install.sh"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("failed download published %s: %v", path, err)
		}
	}
}

func TestPagesRejectsInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {"--bootstrap", "extra"}} {
		if err := run(args...); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("args %q: %v", args, err)
		}
	}
}
