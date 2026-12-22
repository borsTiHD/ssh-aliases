package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	amd64Archive  = "ssha_linux_amd64.tar.gz"
	arm64Archive  = "ssha_linux_arm64.tar.gz"
	checksumsFile = "ssha_SHA256SUMS"
)

func TestInstallationCommands(t *testing.T) {
	commands, quickCommands := homeCommand(t, "install-code"), homeCommand(t, "quick-install-code")
	if strings.Contains(quickCommands, "\n") {
		t.Fatal("quick installation must be a single line")
	}
	fixtures, bin := t.TempDir(), t.TempDir()
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	installer := strings.Replace(string(readFile(t, "../../scripts/install.sh")), "@VERSION@", "v1.10.0", 1)
	write(filepath.Join(fixtures, "install.sh"), installer)
	var checksums strings.Builder
	for _, name := range []string{amd64Archive, arm64Archive} {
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
		write(filepath.Join(fixtures, name), archive.String())
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256(archive.Bytes()), name)
	}
	// Releases also list install.sh, which must not affect the archive check.
	fmt.Fprintf(&checksums, "%x  install.sh\n", sha256.Sum256([]byte(installer)))
	write(filepath.Join(fixtures, checksumsFile), checksums.String())

	write(filepath.Join(bin, "curl"), `#!/bin/sh
set -eu
[ "$1 $2 $3 $4 $5" = '-fL --proto =https --proto-redir =https' ] || exit 90
shift 5
if [ "$#" -eq 1 ]; then
  [ "$1" = "$LATEST/install.sh" ] || exit 91
  printf '%s\n' "$1" >> "$REQUEST_LOG"
  if [ "$FAIL_FILE" = install.sh ]; then
    sed '$d' "$FIXTURES/install.sh"
    exit 22
  fi
  if [ "$CORRUPT_FILE" = install.sh ]; then
    head -c 280 "$FIXTURES/install.sh"
    exit 18
  fi
  cat "$FIXTURES/install.sh"
  exit 0
fi
[ "$#" -eq 3 ] && [ "$1" = -o ] && [ "$3" = "$ASSETS/$2" ] || exit 91
printf '%s\n' "$3" >> "$REQUEST_LOG"
[ "$2" != "$FAIL_FILE" ] || exit 22
cp "$FIXTURES/$2" "$2"
if [ "$2" = "$CORRUPT_FILE" ]; then printf bad >> "$2"; fi
`)
	write(filepath.Join(bin, "uname"), `#!/bin/sh
set -eu
case "$1" in
  -s) printf '%s\n' "$TEST_SYSTEM" ;;
  -m) printf '%s\n' "$TEST_MACHINE" ;;
  *) exit 93 ;;
esac
`)
	for _, mode := range []string{"manual", "script"} {
		for _, tc := range []struct {
			name, arch, fail, corrupt, system, machine string
		}{
			{"amd64", "amd64", "", "", "Linux", "x86_64"},
			{"arm64", "arm64", "", "", "Linux", "aarch64"},
			{"amd64 alias", "amd64", "", "", "Linux", "amd64"},
			{"arm64 alias", "arm64", "", "", "Linux", "arm64"},
			{"archive download failure", "amd64", amd64Archive, "", "Linux", "x86_64"},
			{"checksum download failure", "amd64", checksumsFile, "", "Linux", "x86_64"},
			{"checksum mismatch", "amd64", "", amd64Archive, "Linux", "x86_64"},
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
				directory, home, temp := t.TempDir(), t.TempDir(), t.TempDir()
				log := filepath.Join(directory, "requests")
				command, assets := strings.Replace(commands, "ARCH=amd64", "ARCH="+tc.arch, 1), latestDownload
				if mode == "script" {
					command, assets = quickCommands, releases+"/download/v1.10.0"
				} else {
					// Unrelated or outdated files must not fail the archive check.
					write(filepath.Join(directory, "install.sh"), "other")
					write(filepath.Join(directory, map[string]string{"amd64": arm64Archive, "arm64": amd64Archive}[tc.arch]), "old")
				}
				cmd := exec.Command("sh", "-c", command)
				cmd.Dir = directory
				cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"),
					"LATEST="+latestDownload, "ASSETS="+assets, "FIXTURES="+fixtures, "REQUEST_LOG="+log,
					"FAIL_FILE="+tc.fail, "CORRUPT_FILE="+tc.corrupt,
					"TMPDIR="+temp, "TEST_SYSTEM="+tc.system, "TEST_MACHINE="+tc.machine)
				out, err := cmd.CombinedOutput()
				failure := tc.fail != "" || tc.corrupt != "" || scriptOnly
				if (err != nil) != failure {
					t.Fatalf("installation: %v, %s; want failure %v", err, out, failure)
				}
				installed := filepath.Join(home, ".local/bin/ssha")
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
				wantRequests := 2
				if tc.fail == amd64Archive {
					wantRequests = 1
				}
				if mode == "script" {
					wantRequests++
					if scriptOnly {
						wantRequests = 1
					}
				}
				if requests := string(readFile(t, log)); strings.Count(requests, "\n") != wantRequests {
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
