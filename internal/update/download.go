package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DownloadRelease downloads the release assets of manifest from the public
// release download URL and verifies both archives against the checksum file.
func (g GitHub) DownloadRelease(ctx context.Context, manifest Manifest, directory string) error {
	if err := g.validate(); err != nil {
		return err
	}
	if _, ok := stableVersion(manifest.Version); !ok {
		return fmt.Errorf("cannot download invalid stable release %q", manifest.Version)
	}
	files := manifest.Files()
	base := strings.TrimRight(g.ServerURL, "/") + "/" + g.Repository + "/releases/download/" +
		url.PathEscape(manifest.Version) + "/"
	response, err := getResponse(ctx, g.Client, base+files.Checksums, nil, true)
	if err != nil {
		return fmt.Errorf("download checksums: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
	closeErr := response.Body.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return fmt.Errorf("read checksums: %w", err)
	}
	if len(data) > 4096 {
		return errors.New("release checksum file exceeds size limit")
	}
	checksums, err := parseChecksums(data, files)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return fmt.Errorf("create download directory: %w", err)
	}
	for _, name := range []string{files.AMD64, files.ARM64} {
		if err := g.downloadArchive(ctx, base+name, filepath.Join(directory, name), checksums[name]); err != nil {
			return fmt.Errorf("download %s: %w", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(directory, files.Checksums), data, 0644); err != nil {
		return fmt.Errorf("write checksum file: %w", err)
	}
	return nil
}

func parseChecksums(data []byte, files ReleaseFiles) (map[string]string, error) {
	checksums := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 || len(parts[0]) != 64 {
			return nil, errors.New("invalid release checksum file")
		}
		name := strings.TrimPrefix(parts[1], "*")
		if name != files.AMD64 && name != files.ARM64 {
			return nil, fmt.Errorf("unexpected file in release checksums: %q", name)
		}
		if _, err := hex.DecodeString(parts[0]); err != nil {
			return nil, fmt.Errorf("invalid SHA-256 checksum for %s: %w", name, err)
		}
		if _, exists := checksums[name]; exists {
			return nil, fmt.Errorf("duplicate release checksum for %s", name)
		}
		checksums[name] = strings.ToLower(parts[0])
	}
	if len(checksums) != 2 {
		return nil, errors.New("release checksums must include both amd64 and arm64 archives")
	}
	return checksums, nil
}

func (g GitHub) downloadArchive(ctx context.Context, endpoint, path, checksum string) error {
	response, err := getResponse(ctx, g.Client, endpoint, nil, true)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	const maxArchiveSize = 128 * 1024 * 1024
	size, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maxArchiveSize+1))
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	if size > maxArchiveSize {
		return errors.New("release archive exceeds 128 MiB size limit")
	}
	if hex.EncodeToString(hash.Sum(nil)) != checksum {
		return errors.New("SHA-256 checksum mismatch")
	}
	return nil
}
