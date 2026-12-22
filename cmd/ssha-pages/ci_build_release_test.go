package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// releaseEnv returns the test environment without variables that would
// change the outcome of scripts/ci-build-release.sh, plus the given overrides.
func releaseEnv(extra ...string) []string {
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		switch key {
		case "SOURCE_DATE_EPOCH", "SSHA_UPDATE_URL", "GOFLAGS", "GOAMD64", "GOARM64", "GIT_DIR":
			continue
		}
		env = append(env, value)
	}
	return append(env, extra...)
}

// releaseTree copies scripts/ci-build-release.sh into a temporary project with a fake
// go command, so archive creation is tested without compiling.
func releaseTree(t *testing.T) (root string, env []string) {
	t.Helper()
	for _, tool := range []string{"bash", "tar", "gzip", "sha256sum", "mktemp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	if out, err := exec.Command("tar", "--version").Output(); err != nil || !strings.Contains(string(out), "GNU tar") {
		t.Skip("GNU tar is unavailable")
	}
	root = t.TempDir()
	script, err := os.ReadFile("../../scripts/ci-build-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"scripts/ci-build-release.sh": string(script),
		"README.md":                   "# ssha\n",
		// The fake binary records the build settings that affect real output.
		"bin/go": `#!/bin/sh
set -eu
out=
while [ "$#" -gt 0 ]; do
  [ "$1" = -o ] && out=$2
  shift
done
printf 'binary %s %s %s [%s]\n' "$GOARCH" "${GOAMD64-}" "${GOARM64-}" "${GOFLAGS-}" > "$out"
chmod +x "$out"
`,
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0644)
		if path == "bin/go" {
			mode = 0755
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), mode); err != nil {
			t.Fatal(err)
		}
	}
	return root, []string{"PATH=" + filepath.Join(root, "bin") + ":" + os.Getenv("PATH"),
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(root)}
}

func TestReleaseArchivesAreReproducible(t *testing.T) {
	root, base := releaseTree(t)
	const epoch = 1700000000
	build := func(umask string, readmeTime time.Time, extra ...string) string {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, "dist")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(root, "README.md"), readmeTime, readmeTime); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-c", "umask "+umask+" && exec bash scripts/ci-build-release.sh v1.2.3")
		cmd.Dir = root
		cmd.Env = releaseEnv(append(append(base, "SOURCE_DATE_EPOCH=1700000000"), extra...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("release: %v\n%s", err, out)
		}
		return string(readFile(t, filepath.Join(root, "dist/ssha_v1.2.3_SHA256SUMS")))
	}

	first := build("022", time.Unix(1, 0))
	second := build("002", time.Now(), "GOFLAGS=-tags=other", "GOAMD64=v3", "GOARM64=v9.0")
	if first != second {
		t.Fatalf("checksums differ between builds:\n%s\n%s", first, second)
	}

	for arch, binary := range map[string]string{
		"amd64": "binary amd64 v1 v8.0 []\n",
		"arm64": "binary arm64 v1 v8.0 []\n",
	} {
		data := readFile(t, filepath.Join(root, "dist/ssha_v1.2.3_linux_"+arch+".tar.gz"))
		compressed, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if compressed.Name != "" || !compressed.ModTime.IsZero() {
			t.Errorf("%s: gzip header stores name %q or time %v", arch, compressed.Name, compressed.ModTime)
		}
		archive := tar.NewReader(compressed)
		var names []string
		for {
			header, err := archive.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, header.Name)
			wantMode := map[string]int64{"ssha": 0755, "README.md": 0644}[header.Name]
			if header.Uid != 0 || header.Gid != 0 || header.Uname != "" || header.Gname != "" ||
				header.ModTime.Unix() != epoch || header.Mode != wantMode {
				t.Errorf("%s/%s: uid %d gid %d user %q group %q time %v mode %o",
					arch, header.Name, header.Uid, header.Gid, header.Uname, header.Gname, header.ModTime, header.Mode)
			}
			if header.Name == "ssha" {
				content, err := io.ReadAll(archive)
				if err != nil || string(content) != binary {
					t.Errorf("%s: binary built with %q, want %q (%v)", arch, content, binary, err)
				}
			}
		}
		if strings.Join(names, " ") != "ssha README.md" {
			t.Errorf("%s: archive entries %q", arch, names)
		}
	}
}

func TestReleaseRequiresSourceDateEpoch(t *testing.T) {
	root, base := releaseTree(t)
	for _, extra := range [][]string{nil, {"SOURCE_DATE_EPOCH=yesterday"}} {
		cmd := exec.Command("bash", "scripts/ci-build-release.sh", "v1.2.3")
		cmd.Dir = root
		cmd.Env = releaseEnv(append(base, extra...)...)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "SOURCE_DATE_EPOCH must be a Unix timestamp") {
			t.Fatalf("%q outside Git: %v\n%s", extra, err, out)
		}
		if _, err := os.Stat(filepath.Join(root, "dist")); !os.IsNotExist(err) {
			t.Fatalf("%q: dist was created before validation: %v", extra, err)
		}
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
