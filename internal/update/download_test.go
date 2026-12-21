package update

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadRelease(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		t.Run(fmt.Sprintf("asset-storage-redirect=%v", redirect), func(t *testing.T) {
			manifest := Manifest{Version: "v1.2.3"}
			files := manifest.Files()
			payloads := map[string]string{files.AMD64: "amd64 archive", files.ARM64: "arm64 archive"}
			payloads[files.Checksums] = fmt.Sprintf("%x  %s\n%x  %s\n",
				sha256.Sum256([]byte(payloads[files.AMD64])), files.AMD64,
				sha256.Sum256([]byte(payloads[files.ARM64])), files.ARM64)
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				name := filepath.Base(r.URL.Path)
				if r.Header.Get("Authorization") != "" {
					t.Error("release asset download sent the GitHub token")
				}
				if !strings.HasPrefix(r.URL.Path, "/objects/") {
					if !strings.HasPrefix(r.URL.Path, "/owner/ssha/releases/download/v1.2.3/") || r.Method != http.MethodGet {
						t.Errorf("unexpected asset request: %s, %v", r.URL, r.Header)
					}
					if redirect {
						http.Redirect(w, r, "/objects/"+name, http.StatusFound)
						return
					}
				}
				payload, ok := payloads[name]
				if !ok {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, payload)
			}))
			defer server.Close()
			github := GitHub{APIURL: "https://api.example.test", ServerURL: server.URL, Repository: "owner/ssha", Token: "secret-token", Client: server.Client()}
			directory := filepath.Join(t.TempDir(), "downloads")
			if err := github.DownloadRelease(context.Background(), manifest, directory); err != nil {
				t.Fatal(err)
			}
			for name, want := range payloads {
				got, err := os.ReadFile(filepath.Join(directory, name))
				if err != nil || string(got) != want {
					t.Fatalf("%s: got %q, %v; want %q", name, got, err, want)
				}
			}
			wantCalls := 3
			if redirect {
				wantCalls *= 2
			}
			if calls != wantCalls {
				t.Fatalf("asset calls: %d; expected %d", calls, wantCalls)
			}
		})
	}
}

func TestDownloadReleaseFailures(t *testing.T) {
	manifest := Manifest{Version: "v1.2.3"}
	files := manifest.Files()
	validChecksums := fmt.Sprintf("%x  %s\n%x  %s\n",
		sha256.Sum256([]byte("archive")), files.AMD64, sha256.Sum256([]byte("archive")), files.ARM64)
	for _, tc := range []struct {
		name, checksums, body, want string
		status                      int
	}{
		{"missing archive", validChecksums, "", "HTTP 404", 404},
		{"corrupted archive", validChecksums, "corrupted", "checksum mismatch", 200},
		{"invalid checksums", "not a checksum", "", "invalid release checksum", 200},
		{"oversized checksums", strings.Repeat("x", 4097), "", "exceeds size limit", 200},
		{"missing architecture", strings.Split(validChecksums, "\n")[0] + "\n", "", "both amd64 and arm64", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "_SHA256SUMS") {
					fmt.Fprint(w, tc.checksums)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			github := GitHub{APIURL: "https://api.example.test", ServerURL: server.URL, Repository: "owner/ssha", Token: "secret", Client: server.Client()}
			directory := t.TempDir()
			err := github.DownloadRelease(context.Background(), manifest, directory)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v; expected %q", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(directory, files.Checksums)); !os.IsNotExist(err) {
				t.Fatal("checksums must only be published after both archives verify")
			}
		})
	}
	if err := (GitHub{}).DownloadRelease(context.Background(), manifest, t.TempDir()); err == nil {
		t.Fatal("missing CI configuration was ignored")
	}
}

func TestRejectUnsafeReleaseChecksums(t *testing.T) {
	files := (Manifest{Version: "v1.0.0"}).Files()
	hash := strings.Repeat("a", 64)
	for _, data := range []string{
		hash + "  ../../outside\n",
		hash + "  " + files.AMD64 + "\n" + hash + "  " + files.AMD64 + "\n",
		strings.Repeat("z", 64) + "  " + files.AMD64 + "\n",
	} {
		if _, err := parseChecksums([]byte(data), files); err == nil {
			t.Fatalf("accepted invalid checksum file: %s", data)
		}
	}
}
