package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

func TestThemeControlsAvailableBeforeAndAfterRelease(t *testing.T) {
	for _, version := range []string{"", "v1.0.0"} {
		t.Run(version, func(t *testing.T) {
			var page bytes.Buffer
			if err := renderIndex(&page, update.Manifest{Version: version}, "https://pages.example/version.json"); err != nil {
				t.Fatal(err)
			}
			html := page.String()
			for _, text := range []string{
				`name="color-scheme" content="light dark"`,
				`color-scheme: light dark`, `light-dark(`,
				`:root[data-theme="light"]`, `:root[data-theme="dark"]`,
				`id="theme-select"`, `<option value="system">System</option>`,
				`<option value="light">Hell</option>`, `<option value="dark">Dunkel</option>`,
				`localStorage.getItem(THEME_STORAGE_KEY)`,
				`localStorage.setItem(THEME_STORAGE_KEY, theme.value)`,
				`localStorage.removeItem(THEME_STORAGE_KEY)`,
				`delete root.dataset.theme`, `theme.disabled = false`,
				`id="theme-status"`, `feedback.hidden = false`,
				`background: var(--code-background)`,
			} {
				if !strings.Contains(html, text) {
					t.Errorf("theme feature missing %q", text)
				}
			}
			if strings.Index(html, "localStorage.getItem") > strings.Index(html, "<style>") {
				t.Fatal("saved theme must be restored before styling to avoid a theme flash")
			}
			if strings.Contains(html, `<html lang="de" data-theme=`) {
				t.Fatal("first visit must follow the system rather than force a saved theme")
			}
		})
	}
}
