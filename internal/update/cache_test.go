package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// cacheServer serves the given manifest JSON, or fails while status is set.
type cacheServer struct {
	*httptest.Server
	calls  atomic.Int32
	status atomic.Int32
	body   atomic.Value
}

func newCacheServer(t *testing.T, body string) *cacheServer {
	t.Helper()
	server := &cacheServer{}
	server.body.Store(body)
	server.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.calls.Add(1)
		if status := server.status.Load(); status != 0 {
			w.WriteHeader(int(status))
			return
		}
		w.Write([]byte(server.body.Load().(string)))
	}))
	t.Cleanup(server.Close)
	return server
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func cachedChecker(server *cacheServer, file string, clock *fakeClock) Checker {
	return Checker{URL: server.URL + "/version.json", Client: server.Client(), CacheFile: file, Now: clock.Now}
}

const manifestV2 = `{"version":"v0.2.0","release_url":"https://example.test/release/v0.2.0"}`

func TestCachedSuccessIsReusedUntilTTL(t *testing.T) {
	server := newCacheServer(t, manifestV2)
	clock := &fakeClock{now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)}
	file := filepath.Join(t.TempDir(), "cache", "ssha", "update-check.json")
	checker := cachedChecker(server, file, clock)

	if _, ok := checker.Cached("v0.1.0"); ok {
		t.Fatal("empty cache reported a result")
	}
	got, err := checker.Check(context.Background(), "v0.1.0")
	if err != nil || got.Version != "v0.2.0" {
		t.Fatalf("check: %+v, %v", got, err)
	}
	for _, path := range []string{filepath.Dir(file), file} {
		info, err := os.Stat(path)
		want := os.FileMode(0600)
		if path != file {
			want = 0700
		}
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s: %v, %v; want mode %o", path, info, err, want)
		}
	}

	clock.now = clock.now.Add(DefaultCacheTTL - time.Second)
	if got, ok := checker.Cached("v0.1.0"); !ok || got.Version != "v0.2.0" || got.ReleaseURL != "https://example.test/release/v0.2.0" {
		t.Fatalf("cached update: %+v, %v", got, ok)
	}
	// The cache keeps the latest manifest, so a newer installation is up to date.
	if got, ok := checker.Cached("v0.2.0"); !ok || got.Version != "" {
		t.Fatalf("cached result for installed latest: %+v, %v", got, ok)
	}
	if got, ok := checker.Cached("v0.2.0-rc.1"); !ok || got.Version != "v0.2.0" {
		t.Fatalf("cached result for release candidate: %+v, %v", got, ok)
	}
	if _, ok := checker.Cached("dev"); ok {
		t.Fatal("unversioned build used the cache")
	}
	other := checker
	other.URL = server.URL + "/other.json"
	if _, ok := other.Cached("v0.1.0"); ok {
		t.Fatal("cache for another manifest URL was reused")
	}
	if server.calls.Load() != 1 {
		t.Fatalf("cache hits sent requests: %d", server.calls.Load())
	}

	clock.now = clock.now.Add(time.Second)
	if _, ok := checker.Cached("v0.1.0"); ok {
		t.Fatal("expired cache entry was reused")
	}
	custom := checker
	custom.TTL = 2 * DefaultCacheTTL
	if _, ok := custom.Cached("v0.1.0"); !ok {
		t.Fatal("custom TTL was ignored")
	}
}

func TestCachedFailureBlocksRequestsUntilErrorTTL(t *testing.T) {
	server := newCacheServer(t, manifestV2)
	server.status.Store(http.StatusServiceUnavailable)
	clock := &fakeClock{now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)}
	checker := cachedChecker(server, filepath.Join(t.TempDir(), "update-check.json"), clock)

	if _, err := checker.Check(context.Background(), "v0.1.0"); err == nil {
		t.Fatal("failed request reported success")
	}
	clock.now = clock.now.Add(DefaultErrorTTL - time.Second)
	if got, ok := checker.Cached("v0.1.0"); !ok || got != (Manifest{}) {
		t.Fatalf("recent failure: %+v, %v", got, ok)
	}
	clock.now = clock.now.Add(time.Second)
	if _, ok := checker.Cached("v0.1.0"); ok {
		t.Fatal("expired failure blocked a new check")
	}

	server.status.Store(0)
	if got, err := checker.Check(context.Background(), "v0.1.0"); err != nil || got.Version != "v0.2.0" {
		t.Fatalf("recovered check: %+v, %v", got, err)
	}
	if got, ok := checker.Cached("v0.1.0"); !ok || got.Version != "v0.2.0" {
		t.Fatalf("success did not replace failure: %+v, %v", got, ok)
	}

	server.body.Store(`{"version":"v0.3.0","release_url":"javascript:alert(1)"}`)
	if _, err := checker.Check(context.Background(), "v0.1.0"); err == nil {
		t.Fatal("invalid manifest was accepted")
	}
	if got, ok := checker.Cached("v0.1.0"); !ok || got != (Manifest{}) {
		t.Fatalf("invalid manifest must be cached as a failure: %+v, %v", got, ok)
	}
}

func TestCanceledCheckIsNotCached(t *testing.T) {
	server := newCacheServer(t, manifestV2)
	file := filepath.Join(t.TempDir(), "update-check.json")
	checker := cachedChecker(server, file, &fakeClock{now: time.Now()})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := checker.Check(ctx, "v0.1.0"); err == nil {
		t.Fatal("canceled check succeeded")
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("canceled check was cached: %v", err)
	}
}

func TestUnusableCacheIsIgnored(t *testing.T) {
	server := newCacheServer(t, manifestV2)
	clock := &fakeClock{now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)}
	valid := func(url string) string {
		return `{"checked_at":"2026-10-31T11:59:00Z","url":"` + url + `","manifest":` + manifestV2 + `}`
	}
	for name, setup := range map[string]func(t *testing.T, file, url string){
		"invalid JSON": func(t *testing.T, file, url string) {
			writeTestFile(t, file, "{", 0600)
		},
		"oversized": func(t *testing.T, file, url string) {
			writeTestFile(t, file, valid(url)+strings.Repeat(" ", maxCacheSize), 0600)
		},
		"future timestamp": func(t *testing.T, file, url string) {
			writeTestFile(t, file, strings.Replace(valid(url), "2026-10-31T11:59:00Z", "2026-10-31T13:00:00Z", 1), 0600)
		},
		"terminal control in release URL": func(t *testing.T, file, url string) {
			writeTestFile(t, file, strings.Replace(valid(url), "release/v0.2.0", "\\u001b[31m", 1), 0600)
		},
		"prerelease manifest": func(t *testing.T, file, url string) {
			writeTestFile(t, file, strings.Replace(valid(url), `"v0.2.0"`, `"v0.2.0-rc.1"`, 1), 0600)
		},
		"failure with manifest": func(t *testing.T, file, url string) {
			writeTestFile(t, file, strings.Replace(valid(url), `"manifest"`, `"failed":true,"manifest"`, 1), 0600)
		},
		"symlinked file": func(t *testing.T, file, url string) {
			target := filepath.Join(t.TempDir(), "target")
			writeTestFile(t, target, valid(url), 0600)
			if err := os.Symlink(target, file); err != nil {
				t.Fatal(err)
			}
		},
		"directory": func(t *testing.T, file, url string) {
			if err := os.Mkdir(file, 0700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "update-check.json")
			checker := cachedChecker(server, file, clock)
			setup(t, file, checker.URL)
			if got, ok := checker.Cached("v0.1.0"); ok {
				t.Fatalf("unusable cache was used: %+v", got)
			}
		})
	}
	file := filepath.Join(t.TempDir(), "update-check.json")
	checker := cachedChecker(server, file, clock)
	writeTestFile(t, file, valid(checker.URL), 0600)
	if got, ok := checker.Cached("v0.1.0"); !ok || got.Version != "v0.2.0" {
		t.Fatalf("valid cache file was not used: %+v, %v", got, ok)
	}
}

func TestCacheWritesAreSafe(t *testing.T) {
	server := newCacheServer(t, manifestV2)
	clock := &fakeClock{now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)}

	t.Run("symlinked file is replaced, not followed", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(t.TempDir(), "target")
		writeTestFile(t, target, "keep", 0600)
		file := filepath.Join(dir, "update-check.json")
		if err := os.Symlink(target, file); err != nil {
			t.Fatal(err)
		}
		checker := cachedChecker(server, file, clock)
		if got, err := checker.Check(context.Background(), "v0.1.0"); err != nil || got.Version != "v0.2.0" {
			t.Fatalf("check: %+v, %v", got, err)
		}
		if data, err := os.ReadFile(target); err != nil || string(data) != "keep" {
			t.Fatalf("symlink target changed: %q, %v", data, err)
		}
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("cache file: %v, %v", info, err)
		}
		if _, ok := checker.Cached("v0.1.0"); !ok {
			t.Fatal("replaced cache file is unusable")
		}
	})

	t.Run("symlinked directory is not used", func(t *testing.T) {
		target := t.TempDir()
		dir := filepath.Join(t.TempDir(), "ssha")
		if err := os.Symlink(target, dir); err != nil {
			t.Fatal(err)
		}
		checker := cachedChecker(server, filepath.Join(dir, "update-check.json"), clock)
		if got, err := checker.Check(context.Background(), "v0.1.0"); err != nil || got.Version != "v0.2.0" {
			t.Fatalf("check must work without cache: %+v, %v", got, err)
		}
		if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
			t.Fatalf("wrote through symlinked directory: %v, %v", entries, err)
		}
		if _, ok := checker.Cached("v0.1.0"); ok {
			t.Fatal("cache through symlinked directory was used")
		}
	})

	t.Run("open directory is made private", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "ssha")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		checker := cachedChecker(server, filepath.Join(dir, "update-check.json"), clock)
		if _, err := checker.Check(context.Background(), "v0.1.0"); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 {
			t.Fatalf("cache directory: %v, %v", info, err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Fatalf("temporary files left behind: %v", entries)
		}
	})

	t.Run("unwritable directory does not break the check", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		parent := t.TempDir()
		if err := os.Chmod(parent, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(parent, 0700) })
		checker := cachedChecker(server, filepath.Join(parent, "ssha", "update-check.json"), clock)
		if got, err := checker.Check(context.Background(), "v0.1.0"); err != nil || got.Version != "v0.2.0" {
			t.Fatalf("check: %+v, %v", got, err)
		}
	})
}

func writeTestFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}
