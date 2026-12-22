package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func releaseArchive(t *testing.T, name, binary string) []byte {
	t.Helper()
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte(binary)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestInstall(t *testing.T) {
	const newBinary = "#!/bin/sh\necho 'ssha v0.2.0'\n"
	asset := "ssha_linux_" + runtime.GOARCH + ".tar.gz"
	good := releaseArchive(t, "ssha", newBinary)
	sums := func(archive []byte) string {
		return fmt.Sprintf("%x  other.tar.gz\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256(archive), asset)
	}
	wrongVersion := releaseArchive(t, "ssha", "#!/bin/sh\necho 'ssha v0.1.9'\n")
	broken := releaseArchive(t, "ssha", "#!/bin/sh\nexit 3\n")
	noBinary := releaseArchive(t, "other", newBinary)
	for _, tc := range []struct {
		name      string
		version   string
		archive   []byte
		checksums string
		want      string
	}{
		{"success", "v0.2.0", good, sums(good), ""},
		{"checksum mismatch", "v0.2.0", good, sums(broken), "checksum mismatch"},
		{"checksum missing", "v0.2.0", good, "", "no checksum for"},
		{"checksum duplicate", "v0.2.0", good, sums(good) + sums(good), "invalid release checksum"},
		{"checksum malformed", "v0.2.0", good, "abc  " + asset + "\n", "invalid release checksum"},
		{"not an archive", "v0.2.0", []byte("text"), sums([]byte("text")), "write new binary"},
		{"archive without binary", "v0.2.0", noBinary, sums(noBinary), "does not contain ssha"},
		{"other version", "v0.2.0", wrongVersion, sums(wrongVersion), `reports "ssha v0.1.9"`},
		{"binary does not start", "v0.2.0", broken, sums(broken), "start new version"},
		{"asset missing", "v0.2.0", nil, sums(good), "HTTP 404"},
		{"unsafe version", "v0.2.0/../v0.1.0", good, sums(good), "invalid stable version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/download/v0.2.0/ssha_SHA256SUMS":
					w.Write([]byte(tc.checksums))
				case "/releases/download/v0.2.0/" + asset:
					if tc.archive == nil {
						http.NotFound(w, r)
						return
					}
					http.Redirect(w, r, "/storage", http.StatusFound)
				case "/storage":
					w.Write(tc.archive)
				default:
					t.Errorf("unexpected request %s", r.URL)
				}
			}))
			defer server.Close()
			path := filepath.Join(t.TempDir(), "ssha")
			writeTestFile(t, path, "old", 0755)
			err := Installer{ReleasesURL: server.URL + "/releases", Path: path, Client: server.Client()}.
				Install(context.Background(), tc.version)
			want := newBinary
			if tc.want != "" {
				want = "old"
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got error %v; want %q", err, tc.want)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != want {
				t.Fatalf("installed binary %q, %v; want %q", data, err, want)
			}
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0755 {
				t.Fatalf("installed mode: %v, %v", info, err)
			}
			if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
				t.Fatalf("temporary files left behind: %v, %v", files, err)
			}
		})
	}
}

func TestInstallRequiresReplaceableBinary(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer server.Close()
	directory := t.TempDir()
	file, link := filepath.Join(directory, "ssha"), filepath.Join(directory, "link")
	writeTestFile(t, file, "old", 0755)
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{"missing": filepath.Join(directory, "missing"), "symlink": link, "directory": directory}
	if os.Geteuid() != 0 {
		locked := t.TempDir()
		writeTestFile(t, filepath.Join(locked, "ssha"), "old", 0755)
		if err := os.Chmod(locked, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(locked, 0700) })
		paths["read-only directory"] = filepath.Join(locked, "ssha")
		paths["other owner"] = "/bin/sh"
	}
	for name, path := range paths {
		if err := (Installer{ReleasesURL: server.URL, Path: path, Client: server.Client()}).Install(context.Background(), "v0.2.0"); err == nil {
			t.Errorf("%s: accepted %s", name, path)
		}
	}
	if requests != 0 {
		t.Errorf("%d downloads started for binaries that cannot be replaced", requests)
	}
}
