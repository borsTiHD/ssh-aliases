package release

import (
	"html"
	"regexp"
	"strings"
	"testing"
)

const homePage = "../../docs/home/index.html"

// homeCommand returns the shell commands shown in an element of the home page.
func homeCommand(t *testing.T, id string) string {
	t.Helper()
	match := regexp.MustCompile(`(?s)<code id="` + id + `">(.*?)</code>`).FindSubmatch(readFile(t, homePage))
	if match == nil {
		t.Fatalf("%s is missing from the home page", id)
	}
	return html.UnescapeString(string(match[1]))
}

// The commands are static in three places, so they must not drift apart.
func TestDocumentationUsesTheTestedCommands(t *testing.T) {
	quick, manual := homeCommand(t, "quick-install-code"), homeCommand(t, "install-code")
	for path, commands := range map[string][]string{
		"../../docs/website/index.md":        {quick},
		"../../docs/website/installation.md": {quick, manual},
	} {
		page := string(readFile(t, path))
		for _, command := range commands {
			if !strings.Contains(page, "```sh\n"+command+"\n```") {
				t.Errorf("%s must show the same command as the home page:\n%s", path, command)
			}
		}
	}
}

// A misspelled asset name would only fail for users after the release.
func TestWebsiteLinksOnlyToReleaseAssets(t *testing.T) {
	assets := map[string]bool{
		"ssha_linux_amd64.tar.gz": true, "ssha_linux_arm64.tar.gz": true,
		"ssha_SHA256SUMS": true, "install.sh": true, "version.json": true,
	}
	links := regexp.MustCompile(regexp.QuoteMeta(latestDownload) + `/([A-Za-z0-9._-]+)`)
	for _, path := range []string{
		homePage, "../../docs/website/index.md", "../../docs/website/installation.md", "../../docs/website/updates.md",
	} {
		found := links.FindAllSubmatch(readFile(t, path), -1)
		if len(found) == 0 {
			t.Errorf("%s has no release download links", path)
		}
		for _, link := range found {
			if !assets[string(link[1])] {
				t.Errorf("%s links to unknown release asset %q", path, link[1])
			}
		}
	}
}

func TestHomePageRestoresThemeBeforeStyling(t *testing.T) {
	page := string(readFile(t, homePage))
	if saved := strings.Index(page, "localStorage.getItem"); saved < 0 || saved > strings.Index(page, "<style>") {
		t.Error("saved theme must be restored before styling to avoid a theme flash")
	}
	if strings.Contains(page, `<html lang="en" data-theme=`) {
		t.Error("first visit must follow the system rather than force a saved theme")
	}
}
