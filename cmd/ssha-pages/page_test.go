package main

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func TestDownloadPage(t *testing.T) {
	var page bytes.Buffer
	manifest := update.Manifest{Version: "v1.10.0", ReleaseURL: "https://github.com/owner/ssha/releases/tag/v1.10.0"}
	if err := renderIndex(&page, manifest, "https://pages.example/ssha/version.json"); err != nil {
		t.Fatal(err)
	}
	html := page.String()
	for _, text := range []string{
		`<html lang="en">`, `name="viewport"`, `id="installation"`, `id="arch-select"`,
		`id="copy-install"`, `aria-live="polite"`, `navigator.clipboard.writeText(code.textContent)`,
		`id="quick-install-code"`, `id="copy-quick-install"`, `id="quick-copy-status"`,
		`href="install.sh"`, `https://pages.example/ssha/install.sh?cache=`,
		`navigator.clipboard.writeText(quickCode.textContent)`,
		`href="downloads/ssha_v1.10.0_linux_amd64.tar.gz" download`,
		`href="downloads/ssha_v1.10.0_linux_arm64.tar.gz" download`,
		`href="downloads/ssha_v1.10.0_SHA256SUMS" download`,
		`href="https://github.com/owner/ssha/releases/tag/v1.10.0"`, `Release on GitHub`,
		`VERSION=v1.10.0`, `ARCH=amd64`, `sha256sum --ignore-missing`,
		`DOWNLOAD_BASE=&#39;https://pages.example/ssha/downloads&#39;`,
		`CACHE_BUST=$(date &#43;%s)`, `Cache-Control: no-cache`,
		`curl -fL`, `--proto-redir`, `$DOWNLOAD_BASE/ssha_${VERSION}_linux_${ARCH}.tar.gz`,
		`$DOWNLOAD_BASE/ssha_${VERSION}_linux_${ARCH}.tar.gz?cache=$CACHE_BUST`,
		`$DOWNLOAD_BASE/ssha_${VERSION}_SHA256SUMS?cache=$CACHE_BUST`,
		`install -m 0755`, `.local/bin`, `export PATH=`, `ssha init zsh`, `ssha init bash`,
	} {
		if !strings.Contains(html, text) {
			t.Errorf("download page missing %q", text)
		}
	}
	for _, text := range []string{`<script src=`, `<link rel="stylesheet"`, `#ZgotmplZ`, `No stable release published yet`, `GitLab`, `sign in`} {
		if strings.Contains(html, text) {
			t.Errorf("unexpected content: %q", text)
		}
	}
}

func TestUnreleasedPageHasNoBrokenDownloads(t *testing.T) {
	var page bytes.Buffer
	if err := renderIndex(&page, update.Manifest{}, ""); err != nil {
		t.Fatal(err)
	}
	html := page.String()
	if !strings.Contains(html, "No stable release published yet") {
		t.Fatal("bootstrap page must explain the unreleased state")
	}
	for _, text := range []string{`href="downloads/`, `id="installation"`, `href="version.json"`, `id="copy-install"`, `href="install.sh"`, `id="quick-install-code"`} {
		if strings.Contains(html, text) {
			t.Errorf("unreleased page contains unavailable feature %q", text)
		}
	}
}

func TestDownloadPageEscapesReleaseURL(t *testing.T) {
	var page bytes.Buffer
	if err := renderIndex(&page, update.Manifest{Version: "v1.0.0", ReleaseURL: `https://example.test/"><script>alert(1)</script>`}, "https://pages.example/version.json"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(page.String(), `<script>alert(1)</script>`) {
		t.Fatal("release URL was not escaped")
	}
}

func TestDownloadCommandsRequirePublicHTTPSURL(t *testing.T) {
	for _, endpoint := range []string{"", "http://example.test/version.json", "https://token@example.test/version.json", "://bad"} {
		if err := renderIndex(&bytes.Buffer{}, update.Manifest{Version: "v1.0.0"}, endpoint); err == nil {
			t.Fatalf("accepted invalid public Pages URL %q", endpoint)
		}
	}
	var page bytes.Buffer
	if err := renderIndex(&page, update.Manifest{Version: "v1.0.0"}, "https://pages.example/group/project/version.json?cache=1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "https://pages.example/group/project/downloads") || strings.Contains(page.String(), "cache=1") {
		t.Fatal("download URL must preserve path prefixes and drop manifest queries")
	}
}

// unsafePagesURLs contain characters with shell meaning in the generated
// download commands; scripts/ci-build-release.sh must reject the same values.
var unsafePagesURLs = []string{
	"https://pages.example/$(id)/version.json",
	"https://pages.example/${HOME}/version.json",
	"https://pages.example/`id`/version.json",
	"https://pages.example/a;id/version.json",
	"https://pages.example/a&id/version.json",
	"https://pages.example/a|id/version.json",
	"https://pages.example/o'hare/version.json",
	`https://pages.example/a"b/version.json`,
	"https://pages.example/a b/version.json",
	"https://pages.example/a!b/version.json",
	"https://pages.example/a\\b/version.json",
	"https://pages.example/version.json?x=$(id)",
	"https://pages.example/version.json?a=1&b=2",
	"https://pages.example/version.json#top",
	"https://[::1]/version.json",
	"HTTPS://pages.example/version.json",
}

func TestDownloadCommandsRejectShellMetacharacters(t *testing.T) {
	for _, endpoint := range unsafePagesURLs {
		manifest := update.Manifest{Version: "v1.0.0"}
		if err := renderIndex(&bytes.Buffer{}, manifest, endpoint); err == nil {
			t.Errorf("download page accepted unsafe Pages URL %q", endpoint)
		}
		if err := renderInstaller(&bytes.Buffer{}, manifest, endpoint); err == nil {
			t.Errorf("installer accepted unsafe Pages URL %q", endpoint)
		}
	}
	for endpoint, base := range map[string]string{
		"https://pages.example/version.json":                    "https://pages.example/downloads",
		"https://pages.example":                                 "https://pages.example/downloads",
		"https://pages.example:8443/group/version.json":         "https://pages.example:8443/group/downloads",
		"https://pages.example/a%20b/version.json":              "https://pages.example/a%20b/downloads",
		"https://ssh-aliases-0a1b2c.pages.example/version.json": "https://ssh-aliases-0a1b2c.pages.example/downloads",
	} {
		var installer bytes.Buffer
		if err := renderInstaller(&installer, update.Manifest{Version: "v1.0.0"}, endpoint); err != nil {
			t.Errorf("rejected safe Pages URL %q: %v", endpoint, err)
			continue
		}
		if !strings.Contains(installer.String(), "DOWNLOAD_BASE='"+base+"'") {
			t.Errorf("Pages URL %q: download base %q missing from installer", endpoint, base)
		}
	}
}

func TestReleaseScriptUsesPagesURLPattern(t *testing.T) {
	script, err := os.ReadFile("../../scripts/ci-build-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^safe_url='([^']*)'$`).FindSubmatch(script)
	if match == nil || string(match[1]) != safePagesURL.String() {
		t.Fatalf("scripts/ci-build-release.sh safe_url must equal safePagesURL %q", safePagesURL)
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is unavailable")
	}
	for _, endpoint := range append(unsafePagesURLs, "http://pages.example/version.json") {
		cmd := exec.Command("bash", "../../scripts/ci-build-release.sh", "v1.0.0")
		cmd.Env = append(os.Environ(), "SSHA_UPDATE_URL="+endpoint, "PATH=")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "SSHA_UPDATE_URL must be an HTTPS URL") {
			t.Errorf("release script accepted unsafe SSHA_UPDATE_URL %q: %v, %s", endpoint, err, out)
		}
	}
}
