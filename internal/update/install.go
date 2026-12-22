package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	installTimeout  = 5 * time.Minute
	probeTimeout    = 10 * time.Second
	maxChecksumSize = 16 * 1024
	maxArchiveSize  = 64 * 1024 * 1024
	maxBinarySize   = 256 * 1024 * 1024
	checksumAsset   = "ssha_SHA256SUMS"
)

// Installer replaces the installed binary with a published release.
type Installer struct {
	// ReleasesURL is the releases page that has /download/<version>/<asset>.
	ReleasesURL string
	// Path is the binary to replace, with symlinks resolved.
	Path   string
	Client *http.Client
}

// Check reports why the current user cannot replace the binary. It never
// suggests elevated rights, because the binary may belong to a package manager.
func (i Installer) Check() error {
	info, err := os.Lstat(i.Path)
	if err != nil {
		return fmt.Errorf("inspect installed binary: %w", err)
	}
	const writable = 2
	if !info.Mode().IsRegular() || !ownedByUser(info) || syscall.Access(filepath.Dir(i.Path), writable) != nil {
		return fmt.Errorf("cannot replace %s: the file must belong to the current user and its directory must be writable; update it the way it was installed", i.Path)
	}
	return nil
}

// Install downloads the release, verifies its checksum and starts it once
// before it atomically replaces the installed binary. The previous binary
// stays in place on every error.
func (i Installer) Install(ctx context.Context, version string) error {
	if _, ok := stableVersion(version); !ok {
		return fmt.Errorf("invalid stable version: %q", version)
	}
	if err := i.Check(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()

	base := i.ReleasesURL + "/download/" + version + "/"
	name := "ssha_linux_" + runtime.GOARCH + ".tar.gz"
	checksums, err := request(ctx, i.Client, base+checksumAsset, "application/octet-stream", maxChecksumSize)
	if err != nil {
		return fmt.Errorf("download checksums: %w", err)
	}
	want, err := findChecksum(checksums, name)
	if err != nil {
		return err
	}
	archive, err := request(ctx, i.Client, base+name, "application/octet-stream", maxArchiveSize)
	if err != nil {
		return fmt.Errorf("download %s: %w", name, err)
	}
	if got := sha256.Sum256(archive); got != want {
		return fmt.Errorf("SHA-256 checksum mismatch for %s", name)
	}
	// The same directory keeps the final rename atomic.
	temp, err := os.CreateTemp(filepath.Dir(i.Path), ".ssha-update-*")
	if err != nil {
		return fmt.Errorf("create new binary: %w", err)
	}
	defer os.Remove(temp.Name())
	if err := errors.Join(extractBinary(archive, temp), temp.Chmod(0755), temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("write new binary: %w", err)
	}
	if err := probe(ctx, temp.Name(), version); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), i.Path); err != nil {
		return fmt.Errorf("replace installed binary: %w", err)
	}
	return nil
}

func findChecksum(data []byte, name string) (sum [sha256.Size]byte, err error) {
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		decoded, err := hex.DecodeString(fields[0])
		if err != nil || len(decoded) != sha256.Size || found {
			return sum, fmt.Errorf("invalid release checksum for %s", name)
		}
		copy(sum[:], decoded)
		found = true
	}
	if !found {
		return sum, fmt.Errorf("release has no checksum for %s", name)
	}
	return sum, nil
}

func extractBinary(archive []byte, out io.Writer) error {
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return errors.New("release archive does not contain ssha")
		}
		if err != nil {
			return err
		}
		if header.Name != "ssha" || header.Typeflag != tar.TypeReg {
			continue
		}
		size, err := io.Copy(out, io.LimitReader(reader, maxBinarySize+1))
		if err == nil && size > maxBinarySize {
			err = errors.New("binary exceeds size limit")
		}
		return err
	}
}

// probe runs the new binary once, so that a broken or mislabeled release
// never replaces a working one.
func probe(ctx context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("start new version: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != "ssha "+version {
		return fmt.Errorf("new binary reports %q instead of %q", got, "ssha "+version)
	}
	return nil
}
