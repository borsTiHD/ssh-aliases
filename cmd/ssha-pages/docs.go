package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

const docsDirectory = "docs/.vitepress/dist"

var commitPattern = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)

type docsRelease struct {
	Version           string `json:"version"`
	Commit            string `json:"commit"`
	PagesURL          string `json:"pages_url"`
	Installation      string `json:"installation"`
	QuickInstallation string `json:"quick_installation"`
	Preview           bool   `json:"preview"`
}

type docsBuild struct {
	Version  string            `json:"version"`
	Commit   string            `json:"commit"`
	PagesURL string            `json:"pages_url"`
	Files    map[string]string `json:"files"`
}

func requireReleaseCommit(manifest update.Manifest) error {
	if os.Getenv("GITHUB_REF_TYPE") != "tag" || manifest.Version != os.Getenv("GITHUB_REF_NAME") ||
		!commitPattern.MatchString(os.Getenv("GITHUB_SHA")) {
		return fmt.Errorf("documentation must be built from the highest published stable release %s: use its tag workflow run with GITHUB_SHA; do not re-run an older tag or publish from a branch", manifest.Version)
	}
	return nil
}

func writeDocsInput(manifest update.Manifest, manifestURL string, preview bool) error {
	downloadBase, err := publicDownloadBase(manifestURL)
	if err != nil {
		return err
	}
	var content strings.Builder
	if preview {
		content.WriteString("::: warning Local preview only\nThese example downloads do not exist. A release build supplies verified release data.\n:::\n\n")
	}
	files := manifest.Files()
	fmt.Fprintf(&content, "## Release downloads\n\nRelease **%s**. Choose the architecture reported by `uname -m`:\n\n", manifest.Version)
	fmt.Fprintf(&content, "| Architecture | `uname -m` | Archive |\n|---|---|---|\n| amd64 | `x86_64` or `amd64` | [Download Linux amd64](%s/%s) |\n| arm64 | `aarch64` or `arm64` | [Download Linux arm64](%s/%s) |\n\n", downloadBase, files.AMD64, downloadBase, files.ARM64)
	fmt.Fprintf(&content, "[Download SHA-256 checksums](%s/%s). Verify the archive you download before installing it.\n\n## Installation methods\n\nChoose one tab below before copying the commands. All methods verify the archive and install to `~/.local/bin/ssha`. A failed download or checksum stops installation. No Go, Bun, Node.js or `sudo` is required.\n\n- **Installer - auto-detect:** an optional one-liner detects Linux amd64/arm64 and removes temporary downloads on failure. Requires the same tools plus Bash, `uname`, `mktemp`, `rm` and `rmdir`. It does not modify shell configuration.\n- **Manual - amd64 / arm64:** choose your architecture and run the visible steps in a new, empty download directory. Requires `curl`, `date`, `sha256sum`, `tar`, `mkdir` and `install`.\n\n", downloadBase, files.Checksums)
	fmt.Fprintf(&content, "::: warning Before using the installer tab\nThe installer executes downloaded code. You must trust the download site. The archive checksum does not authenticate the installer script. [Read the installer first](%s/install.sh), or choose a manual tab to inspect each step.\n:::\n\n", strings.TrimSuffix(downloadBase, "/downloads"))
	methods := []struct {
		label    string
		commands string
	}{
		{"Installer - auto-detect", quickInstallationCommand(downloadBase)},
		{"Manual - amd64", installationCommands(manifest.Version, downloadBase, "amd64")},
		{"Manual - arm64", installationCommands(manifest.Version, downloadBase, "arm64")},
	}
	content.WriteString("::: code-group\n\n")
	for _, method := range methods {
		fmt.Fprintf(&content, "```sh [%s]\n%s\n```\n\n", method.label, method.commands)
	}
	content.WriteString(":::\n\n::: details All installation commands (no JavaScript required)\n\nIf tabs are unavailable, expand this section to access every method.\n\n")
	for _, method := range methods {
		fmt.Fprintf(&content, "### %s\n\n```sh\n%s\n```\n\n", method.label, method.commands)
	}
	content.WriteString(":::\n")
	release := docsRelease{
		Version: manifest.Version, Commit: os.Getenv("GITHUB_SHA"),
		PagesURL:          strings.TrimSuffix(downloadBase, "/downloads"),
		Installation:      content.String(),
		QuickInstallation: quickInstallationCommand(downloadBase),
		Preview:           preview,
	}
	if preview {
		release.Commit = ""
	}
	if err := os.MkdirAll("build", 0700); err != nil {
		return fmt.Errorf("create private documentation input directory: %w", err)
	}
	data, err := json.MarshalIndent(release, "", "  ")
	if err != nil {
		return fmt.Errorf("encode documentation release input: %w", err)
	}
	if err := os.WriteFile("build/docs-release.json", append(data, '\n'), 0600); err != nil {
		return fmt.Errorf("write documentation release input: %w", err)
	}
	return nil
}

func verifyDocs(manifest update.Manifest, manifestURL string) error {
	if err := requireReleaseCommit(manifest); err != nil {
		return err
	}
	data, err := os.ReadFile("build/docs.json")
	if err != nil {
		return fmt.Errorf("read documentation build provenance: %w; re-run docs-input and docs-build in this release workflow run", err)
	}
	var build docsBuild
	if err := json.Unmarshal(data, &build); err != nil {
		return fmt.Errorf("decode documentation build provenance: %w", err)
	}
	downloadBase, err := publicDownloadBase(manifestURL)
	if err != nil {
		return err
	}
	if build.Version != manifest.Version || build.Commit != os.Getenv("GITHUB_SHA") ||
		build.PagesURL != strings.TrimSuffix(downloadBase, "/downloads") {
		return errors.New("documentation provenance does not match the release commit and Pages URL; rebuild this release's documentation")
	}
	if build.Files["index.html"] == "" || build.Files["installation.html"] == "" {
		return errors.New("documentation build is incomplete: index.html and installation.html are required")
	}
	info, err := os.Lstat(docsDirectory)
	if err != nil {
		return fmt.Errorf("inspect documentation output directory: %w", err)
	}
	if !info.IsDir() {
		return errors.New("documentation output must be a real directory, not a symlink or file")
	}
	count := 0
	err = filepath.WalkDir(docsDirectory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular documentation output: %s", path)
		}
		name, err := filepath.Rel(docsDirectory, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		expected, exists := build.Files[name]
		if !exists {
			return fmt.Errorf("unexpected documentation output: %s", name)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(content)) != expected {
			return fmt.Errorf("documentation checksum mismatch: %s", name)
		}
		count++
		return nil
	})
	if err != nil {
		return fmt.Errorf("verify documentation artifact: %w", err)
	}
	if count != len(build.Files) {
		return errors.New("documentation artifact is missing files listed in its provenance")
	}
	return nil
}
