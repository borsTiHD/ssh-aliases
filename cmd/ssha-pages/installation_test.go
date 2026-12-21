package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func TestInstallationCommands(t *testing.T) {
	manifest := update.Manifest{Version: "v1.10.0"}
	var page bytes.Buffer
	if err := renderIndex(&page, manifest, "https://pages.example/project/version.json"); err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?s)<code id="install-code">(.*?)</code>`).FindStringSubmatch(page.String())
	if match == nil {
		t.Fatal("installation code missing")
	}
	commands := html.UnescapeString(match[1])
	quickMatch := regexp.MustCompile(`(?s)<code id="quick-install-code">(.*?)</code>`).FindStringSubmatch(page.String())
	if quickMatch == nil {
		t.Fatal("quick installation code missing")
	}
	quickCommands := html.UnescapeString(quickMatch[1])
	if strings.Contains(quickCommands, "\n") {
		t.Fatal("quick installation must be a single line")
	}
	if !strings.Contains(quickCommands, " | sh") || !strings.Contains(quickCommands, "bash -o pipefail") || strings.Contains(quickCommands, "mktemp") {
		t.Fatal("quick installation must pipe directly to sh with download failure propagation")
	}
	fixtures := t.TempDir()
	var installer bytes.Buffer
	if err := renderInstaller(&installer, manifest, "https://pages.example/project/version.json"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixtures, "install.sh"), installer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var checksums strings.Builder
	for _, name := range []string{manifest.Files().AMD64, manifest.Files().ARM64} {
		var archive bytes.Buffer
		compressed := gzip.NewWriter(&archive)
		writer := tar.NewWriter(compressed)
		binary := "#!/bin/sh\nprintf 'ssha v1.10.0\\n'\n"
		if err := writer.WriteHeader(&tar.Header{Name: "ssha", Mode: 0755, Size: int64(len(binary))}); err != nil {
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
		if err := os.WriteFile(filepath.Join(fixtures, name), archive.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256(archive.Bytes()), name)
	}
	if err := os.WriteFile(filepath.Join(fixtures, manifest.Files().Checksums), []byte(checksums.String()), 0600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stub := `#!/bin/sh
set -eu
if [ "$#" -eq 8 ]; then
  [ "$1" = -fL ] && [ "$2" = --proto ] &&
    [ "$3" = =https ] && [ "$4" = --proto-redir ] &&
    [ "$5" = =https ] && [ "$6" = -H ] &&
    [ "$7" = 'Cache-Control: no-cache' ] || exit 90
  [ "$8" = "https://pages.example/project/install.sh?cache=$CACHE_TIME" ] || exit 91
  printf '%s\n' "$8" >> "$REQUEST_LOG"
  if [ "$FAIL_FILE" = install.sh ]; then
    sed '$d' "$FIXTURES/install.sh"
    exit 22
  fi
  if [ "$CORRUPT_FILE" = install.sh ]; then
    head -c 180 "$FIXTURES/install.sh"
    exit 18
  fi
  cat "$FIXTURES/install.sh"
  exit 0
fi
[ "$#" -eq 10 ] && [ "$1" = -fL ] && [ "$2" = --proto ] &&
  [ "$3" = =https ] && [ "$4" = --proto-redir ] &&
  [ "$5" = =https ] && [ "$6" = -H ] &&
  [ "$7" = 'Cache-Control: no-cache' ] && [ "$8" = -o ] || exit 90
[ "${10}" = "https://pages.example/project/downloads/$9?cache=$CACHE_TIME" ] || exit 91
file=$9
printf '%s\n' "${10}" >> "$REQUEST_LOG"
if [ "$file" = "$FAIL_FILE" ]; then
  printf 'touch "$HOME/partial-script-executed"\n' > "$9"
  exit 22
fi
cp "$FIXTURES/$file" "$9"
if [ "$9" = "$CORRUPT_FILE" ]; then printf bad >> "$9"; fi
`
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	dateStub := `#!/bin/sh
set -eu
[ "$#" -eq 1 ] && [ "$1" = +%s ] || exit 92
printf '%s\n' "$CACHE_TIME"
`
	if err := os.WriteFile(filepath.Join(bin, "date"), []byte(dateStub), 0700); err != nil {
		t.Fatal(err)
	}
	unameStub := `#!/bin/sh
set -eu
case "$1" in
  -s) printf '%s\n' "$TEST_SYSTEM" ;;
  -m) printf '%s\n' "$TEST_MACHINE" ;;
  *) exit 93 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "uname"), []byte(unameStub), 0700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"manual", "script"} {
		for i, tc := range []struct {
			name, arch, fail, corrupt, system, machine string
		}{
			{"amd64", "amd64", "", "", "Linux", "x86_64"},
			{"arm64", "arm64", "", "", "Linux", "aarch64"},
			{"amd64 alias", "amd64", "", "", "Linux", "amd64"},
			{"arm64 alias", "arm64", "", "", "Linux", "arm64"},
			{"archive download failure", "amd64", manifest.Files().AMD64, "", "Linux", "x86_64"},
			{"checksum download failure", "amd64", manifest.Files().Checksums, "", "Linux", "x86_64"},
			{"checksum mismatch", "amd64", "", manifest.Files().AMD64, "Linux", "x86_64"},
			{"installer download failure", "amd64", "install.sh", "", "Linux", "x86_64"},
			{"truncated installer", "amd64", "", "install.sh", "Linux", "x86_64"},
			{"unsupported OS", "amd64", "", "", "Darwin", "x86_64"},
			{"unsupported architecture", "amd64", "", "", "Linux", "riscv64"},
		} {
			scriptOnly := tc.fail == "install.sh" || tc.corrupt == "install.sh" || tc.system != "Linux" || tc.machine == "riscv64"
			if mode == "manual" && scriptOnly {
				continue
			}
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				directory, home := t.TempDir(), t.TempDir()
				temp := t.TempDir()
				log := filepath.Join(directory, "requests")
				command := strings.Replace(commands, "ARCH=amd64", "ARCH="+tc.arch, 1)
				if mode == "script" {
					command = quickCommands
				}
				cmd := exec.Command("sh", "-c", command)
				cmd.Dir = directory
				cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"),
					"FIXTURES="+fixtures, "REQUEST_LOG="+log, "FAIL_FILE="+tc.fail, "CORRUPT_FILE="+tc.corrupt,
					"TMPDIR="+temp, "TEST_SYSTEM="+tc.system, "TEST_MACHINE="+tc.machine,
					fmt.Sprintf("CACHE_TIME=%d", 1792390000+i))
				out, err := cmd.CombinedOutput()
				failure := tc.fail != "" || tc.corrupt != "" || scriptOnly
				if (err != nil) != failure {
					t.Fatalf("installation: %v, %s; want failure %v", err, out, failure)
				}
				installed := filepath.Join(home, ".local/bin/ssha")
				if _, err := os.Stat(filepath.Join(home, "partial-script-executed")); !os.IsNotExist(err) {
					t.Fatal("partially downloaded script was executed")
				}
				if failure {
					if _, err := os.Stat(installed); !os.IsNotExist(err) {
						t.Fatal("failed download or checksum must not install a binary")
					}
				} else if info, err := os.Stat(installed); err != nil || info.Mode().Perm() != 0755 || !strings.Contains(string(out), "ssha v1.10.0") {
					t.Fatalf("installed binary: %v, %v, %s", info, err, out)
				}
				if mode == "script" && failure && tc.fail != "install.sh" && tc.corrupt != "install.sh" && !strings.Contains(string(out), "ssha installer:") {
					t.Fatalf("installer failed without contextual error: %s", out)
				}
				requests, err := os.ReadFile(log)
				if err != nil {
					t.Fatal(err)
				}
				wantRequests := 2
				if tc.fail == manifest.Files().AMD64 {
					wantRequests = 1
				}
				if mode == "script" {
					wantRequests++
					if scriptOnly {
						wantRequests = 1
					}
				}
				if strings.Count(string(requests), "\n") != wantRequests {
					t.Fatalf("unexpected download requests: %s", requests)
				}
				if files, err := os.ReadDir(temp); err != nil || len(files) != 0 {
					t.Fatalf("temporary downloads not cleaned up: %v, %v", files, err)
				}
				if mode == "script" {
					if files, err := os.ReadDir(directory); err != nil || len(files) != 1 || files[0].Name() != "requests" {
						t.Fatalf("installer modified working directory: %v, %v", files, err)
					}
				}
			})
		}
	}
}
