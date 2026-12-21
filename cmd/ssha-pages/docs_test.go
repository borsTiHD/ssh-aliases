package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/ssha"
	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func prepareDocsArtifact(t *testing.T, version, pagesURL string) {
	t.Helper()
	commit := strings.Repeat("a", 40)
	t.Setenv("GITHUB_REF_TYPE", "tag")
	t.Setenv("GITHUB_REF_NAME", version)
	t.Setenv("GITHUB_SHA", commit)
	build := docsBuild{Version: version, Commit: commit, PagesURL: pagesURL, Files: map[string]string{}}
	for _, name := range []string{"index.html", "installation.html"} {
		content := []byte("<h1>Documentation " + version + "</h1>")
		build.Files[name] = fmt.Sprintf("%x", sha256.Sum256(content))
		if err := os.MkdirAll(docsDirectory, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(docsDirectory, name), content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(build)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("build", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("build/docs.json", data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDocsInputReusesInstallationCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GITHUB_SHA", strings.Repeat("a", 40))
	manifest := update.Manifest{Version: "v1.10.0"}
	if err := writeDocsInput(manifest, "https://pages.example/project/version.json", false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("build/docs-release.json")
	if err != nil {
		t.Fatal(err)
	}
	var release docsRelease
	if err := json.Unmarshal(data, &release); err != nil {
		t.Fatal(err)
	}
	if release.PagesURL != "https://pages.example/project" || release.Preview {
		t.Fatalf("unexpected release data: %+v", release)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		want := installationCommands(manifest.Version, "https://pages.example/project/downloads", arch)
		if !strings.Contains(release.Installation, "```sh [Manual - "+arch+"]\n"+want+"\n```") {
			t.Fatalf("%s installation commands differ from the tested download-page commands", arch)
		}
	}
	quick := quickInstallationCommand("https://pages.example/project/downloads")
	if release.QuickInstallation != quick {
		t.Fatal("documentation quick installation differs from the download-page installer")
	}
	if !strings.Contains(release.Installation, "```sh [Installer - auto-detect]\n"+quick+"\n```") {
		t.Fatal("documentation installer differs from the download-page installer")
	}
	installerIndex := strings.Index(release.Installation, "```sh [Installer - auto-detect]")
	manualIndex := strings.Index(release.Installation, "```sh [Manual - amd64]")
	if installerIndex < 0 || manualIndex < 0 || installerIndex >= manualIndex {
		t.Fatal("auto-detect installation method must be displayed first")
	}
	_, fallback, found := strings.Cut(release.Installation, "::: details All installation commands (no JavaScript required)\n")
	if !found {
		t.Fatal("all installation methods must remain accessible without JavaScript")
	}
	for _, commands := range []string{
		installationCommands(manifest.Version, "https://pages.example/project/downloads", "amd64"),
		installationCommands(manifest.Version, "https://pages.example/project/downloads", "arm64"),
		quick,
	} {
		if !strings.Contains(fallback, "```sh\n"+commands+"\n```") {
			t.Fatal("non-tabbed fallback must contain the same complete installation commands")
		}
	}
}

func TestPagesRejectsInvalidDocsArtifact(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(t *testing.T)
		want string
	}{
		{"missing provenance", func(t *testing.T) { mustRemove(t, "build/docs.json") }, "provenance"},
		{"old tag", func(t *testing.T) { t.Setenv("GITHUB_REF_NAME", "v0.1.0") }, "highest published"},
		{"branch run", func(t *testing.T) { t.Setenv("GITHUB_REF_TYPE", "branch") }, "highest published"},
		{"different commit", func(t *testing.T) { t.Setenv("GITHUB_SHA", strings.Repeat("b", 40)) }, "provenance does not match"},
		{"different Pages URL", func(t *testing.T) { t.Setenv("SSHA_UPDATE_URL", "https://pages.example/new/version.json") }, "provenance does not match"},
		{"missing page", func(t *testing.T) { mustRemove(t, docsDirectory+"/installation.html") }, "missing files"},
		{"changed page", func(t *testing.T) { mustWrite(t, docsDirectory+"/installation.html", "changed") }, "checksum mismatch"},
		{"unexpected file", func(t *testing.T) { mustWrite(t, docsDirectory+"/secret.md", "not public") }, "unexpected"},
		{"symlink", func(t *testing.T) {
			mustRemove(t, docsDirectory+"/installation.html")
			if err := os.Symlink("index.html", docsDirectory+"/installation.html"); err != nil {
				t.Fatal(err)
			}
		}, "non-regular"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/releases/download/") {
					t.Error("invalid documentation must fail before downloading release files")
				}
				w.Write([]byte(releaseList(server.URL, "v0.2.0")))
			}))
			defer server.Close()
			previous := http.DefaultClient
			http.DefaultClient = server.Client()
			defer func() { http.DefaultClient = previous }()
			t.Chdir(t.TempDir())
			setGitHubEnv(t, server.URL, "private-test-token")
			t.Setenv("SSHA_UPDATE_URL", "https://pages.example/version.json")
			prepareDocsArtifact(t, "v0.2.0", "https://pages.example")
			tc.edit(t)
			if err := run(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q error, got %v", tc.want, err)
			}
			if _, err := os.Stat("public"); !os.IsNotExist(err) {
				t.Fatal("invalid documentation must not create a deployable site")
			}
		})
	}
}

func TestPagesRejectsReleaseAppearingDuringPreparation(t *testing.T) {
	for _, bootstrap := range []bool{false, true} {
		t.Run(map[bool]string{true: "bootstrap", false: "release"}[bootstrap], func(t *testing.T) {
			requests := 0
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if serveReleaseFiles(w, r, "v0.2.0") {
					return
				}
				requests++
				switch {
				case requests > 1:
					w.Write([]byte(releaseList(server.URL, "v0.3.0")))
				case bootstrap:
					w.Write([]byte(`[]`))
				default:
					w.Write([]byte(releaseList(server.URL, "v0.2.0")))
				}
			}))
			defer server.Close()
			previous := http.DefaultClient
			http.DefaultClient = server.Client()
			defer func() { http.DefaultClient = previous }()
			t.Chdir(t.TempDir())
			setGitHubEnv(t, server.URL, "test-token")
			t.Setenv("SSHA_UPDATE_URL", "https://pages.example/version.json")
			prepareDocsArtifact(t, "v0.2.0", "https://pages.example")
			var err error
			if bootstrap {
				err = run("--bootstrap")
			} else {
				err = run()
			}
			if err == nil || !strings.Contains(err.Error(), "release appeared") {
				t.Fatalf("newer release must block deployment: %v", err)
			}
			if _, err := os.Stat("public"); !os.IsNotExist(err) {
				t.Fatal("new release must leave no deployable output")
			}
		})
	}
}

func TestDocsPreviewIsExplicitAndForbiddenInCI(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CI", "")
	if err := run("--docs-preview"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile("build/docs-release.json")
	if err != nil || !bytes.Contains(data, []byte(`"preview": true`)) {
		t.Fatalf("preview data: %s, %v", data, err)
	}
	t.Setenv("CI", "true")
	if err := run("--docs-preview"); err == nil {
		t.Fatal("CI must not generate preview documentation")
	}
}

func TestDocumentationJSONExamplesMatchCLI(t *testing.T) {
	data, err := os.ReadFile("../../docs/website/reference/json.md")
	if err != nil {
		t.Fatal(err)
	}
	examples := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindAllSubmatch(data, -1)
	if len(examples) != 2 {
		t.Fatal("expected complete alias and host JSON examples")
	}
	home := t.TempDir()
	config := filepath.Join(home, ".config")
	for _, path := range []string{filepath.Join(config, "ssha/remote/hosts"), filepath.Join(home, ".ssh")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(config, "ssha/shared"), "alias ll='ls -la'\n")
	mustWrite(t, filepath.Join(config, "ssha/remote/hosts/server-a"), "alias ll='ls -lah'\n")
	mustWrite(t, filepath.Join(home, ".ssh/config"), "Host server-a\n")
	for i, args := range [][]string{{"list", "--json", "server-a"}, {"hosts", "--json"}} {
		var output bytes.Buffer
		app := ssha.App{Home: home, ConfigHome: config, Out: &output}
		if err := app.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		var want, got any
		if err := json.Unmarshal(examples[i][1], &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(output.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("documented %v JSON does not match the CLI:\n%s", args, output.String())
		}
	}
}

func TestPagesWithBuiltDocumentation(t *testing.T) {
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("Bun is not installed; docs-build runs separately in CI")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules/vitepress/package.json")); os.IsNotExist(err) {
		t.Skip("run bun install to enable the full documentation integration test")
	} else if err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !serveReleaseFiles(w, r, "v0.2.0") {
			w.Write([]byte(releaseList(server.URL, "v0.2.0")))
		}
	}))
	defer server.Close()
	previous := http.DefaultClient
	http.DefaultClient = server.Client()
	defer func() { http.DefaultClient = previous }()
	t.Chdir(t.TempDir())
	t.Setenv("CI", "true")
	setGitHubEnv(t, server.URL, "integration-token-never-public")
	t.Setenv("SSHA_UPDATE_URL", "https://pages.example/project/version.json")
	t.Setenv("GITHUB_REF_TYPE", "tag")
	t.Setenv("GITHUB_REF_NAME", "v0.2.0")
	t.Setenv("GITHUB_SHA", strings.Repeat("a", 40))
	for _, directory := range []string{"docs/website", "scripts"} {
		if err := os.CopyFS(directory, os.DirFS(filepath.Join(root, directory))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"package.json", "tsconfig.json", ".tool-versions", "docs/.vitepress/config.mts"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "node_modules"), "node_modules"); err != nil {
		t.Fatal(err)
	}
	if err := run("--docs-input"); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(bun, "run", "docs:build")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build documentation: %v\n%s", err, output)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile("public/docs/installation.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"v0.2.0", "/project/docs/", "ssha_v0.2.0_linux_amd64.tar.gz", "ssha_v0.2.0_linux_arm64.tar.gz"} {
		if !bytes.Contains(content, []byte(text)) {
			t.Fatalf("static installation page is missing %q", text)
		}
	}
	if bytes.Contains(content, []byte("integration-token")) || bytes.Contains(content, []byte("Local preview")) {
		t.Fatal("release page must not contain tokens or preview defaults")
	}
}

func mustRemove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
