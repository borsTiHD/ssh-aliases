package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func main() {
	if err := run(os.Args[1:]...); err != nil {
		fmt.Fprintln(os.Stderr, "ssha-pages:", err)
		os.Exit(1)
	}
}

func run(args ...string) (resultErr error) {
	bootstrap := len(args) == 1 && args[0] == "--bootstrap"
	docsInput := len(args) == 1 && args[0] == "--docs-input"
	docsPreview := len(args) == 1 && args[0] == "--docs-preview"
	if len(args) > 0 && !bootstrap && !docsInput && !docsPreview {
		return errors.New("usage: ssha-pages [--bootstrap|--docs-input|--docs-preview]")
	}
	if docsPreview {
		if os.Getenv("CI") != "" {
			return errors.New("documentation preview data is not allowed in CI")
		}
		return writeDocsInput(update.Manifest{Version: "v0.0.0"}, "https://example.invalid/version.json", true)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	github := update.GitHub{
		APIURL: os.Getenv("GITHUB_API_URL"), ServerURL: os.Getenv("GITHUB_SERVER_URL"),
		Repository: os.Getenv("GITHUB_REPOSITORY"), Token: os.Getenv("GITHUB_TOKEN"),
	}
	manifest, err := github.LatestRelease(ctx)
	if err != nil && !(bootstrap && errors.Is(err, update.ErrNoStableRelease)) {
		return err
	}
	var index bytes.Buffer
	manifestURL := os.Getenv("SSHA_UPDATE_URL")
	if manifestURL == "" && os.Getenv("SSHA_PAGES_URL") != "" {
		manifestURL = strings.TrimRight(os.Getenv("SSHA_PAGES_URL"), "/") + "/version.json"
	}
	if bootstrap && manifest.Version != "" {
		return errors.New("a stable release exists; bootstrap must not replace the complete site: re-run docs-input, docs-build and pages in the highest stable release workflow run")
	}
	if docsInput {
		if err := requireReleaseCommit(manifest); err != nil {
			return err
		}
		return writeDocsInput(manifest, manifestURL, false)
	}
	if !bootstrap {
		if err := verifyDocs(manifest, manifestURL); err != nil {
			return err
		}
	}
	if _, err := os.Lstat("public"); err == nil {
		return errors.New("Pages output public already exists; use a clean workspace")
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect Pages output directory: %w", err)
	}
	staging, err := os.MkdirTemp(".", ".ssha-pages-")
	if err != nil {
		return fmt.Errorf("create Pages staging directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(staging); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("remove Pages staging directory: %w", err))
		}
	}()
	if err := renderIndex(&index, manifest, manifestURL); err != nil {
		return err
	}
	if manifest.Version != "" {
		if err := github.DownloadRelease(ctx, manifest, staging+"/downloads"); err != nil {
			return fmt.Errorf("prepare public release downloads: %w", err)
		}
	}
	if manifest.Version != "" {
		var installer bytes.Buffer
		if err := renderInstaller(&installer, manifest, manifestURL); err != nil {
			return err
		}
		data, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return fmt.Errorf("encode version manifest: %w", err)
		}
		if err := os.WriteFile(staging+"/version.json", append(data, '\n'), 0644); err != nil {
			return fmt.Errorf("write version manifest: %w", err)
		}
		if err := os.WriteFile(staging+"/install.sh", installer.Bytes(), 0644); err != nil {
			return fmt.Errorf("write installer: %w", err)
		}
	}
	if !bootstrap {
		if err := os.CopyFS(staging+"/docs", os.DirFS(docsDirectory)); err != nil {
			return fmt.Errorf("copy verified documentation: %w", err)
		}
	}
	if err := os.WriteFile(staging+"/index.html", index.Bytes(), 0644); err != nil {
		return fmt.Errorf("write Pages index: %w", err)
	}
	// Recheck after downloads: a newer release may have appeared during preparation.
	current, err := github.LatestRelease(ctx)
	if bootstrap && !errors.Is(err, update.ErrNoStableRelease) {
		if err != nil {
			return err
		}
		return errors.New("a stable release appeared during bootstrap; publish its complete site from the release workflow")
	}
	if !bootstrap {
		if err != nil {
			return err
		}
		if current != manifest {
			return errors.New("a newer stable release appeared during Pages preparation; re-run its release workflow instead")
		}
	}
	if err := os.Chmod(staging, 0755); err != nil {
		return fmt.Errorf("set Pages directory mode: %w", err)
	}
	if err := os.Rename(staging, "public"); err != nil {
		return fmt.Errorf("publish complete Pages output: %w", err)
	}
	if manifest.Version == "" {
		fmt.Println("Publishing Pages bootstrap without version metadata: no stable release exists yet")
	} else {
		fmt.Println("Publishing version metadata for", manifest.Version)
	}
	return nil
}
