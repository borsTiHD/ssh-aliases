package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"regexp"
	"strings"
	texttemplate "text/template"

	"github.com/borsTiHD/ssh-aliases/internal/update"
)

//go:embed index.html
var indexTemplate string

//go:embed install.sh
var installerTemplate string

// safePagesURL restricts the Pages URL to characters that are inert in the
// generated shell commands, which embed it in single and double quotes.
// scripts/ci-build-release.sh applies the same pattern to SSHA_UPDATE_URL.
var safePagesURL = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~%/-]*)?(\?[A-Za-z0-9._~%=-]*)?$`)

func publicDownloadBase(manifestURL string) (string, error) {
	endpoint, err := url.Parse(manifestURL)
	if err != nil || !safePagesURL.MatchString(manifestURL) {
		return "", fmt.Errorf("an HTTPS Pages URL without credentials is required for download commands: set SSHA_UPDATE_URL or SSHA_PAGES_URL using only ASCII letters, digits and . _ ~ %% / - (optional query also =)")
	}
	return endpoint.ResolveReference(&url.URL{Path: "downloads"}).String(), nil
}

func renderIndex(out io.Writer, manifest update.Manifest, manifestURL string) error {
	downloadBase := ""
	if manifest.Version != "" {
		var err error
		downloadBase, err = publicDownloadBase(manifestURL)
		if err != nil {
			return err
		}
	}
	page, err := template.New("index").Parse(indexTemplate)
	if err != nil {
		return fmt.Errorf("parse download page: %w", err)
	}
	data := struct {
		update.Manifest
		Files             update.ReleaseFiles
		Installation      string
		QuickInstallation string
	}{
		Manifest:          manifest,
		Files:             manifest.Files(),
		Installation:      installationCommands(manifest.Version, downloadBase, "amd64"),
		QuickInstallation: quickInstallationCommand(downloadBase),
	}
	if err := page.Execute(out, data); err != nil {
		return fmt.Errorf("render download page: %w", err)
	}
	return nil
}

func quickInstallationCommand(downloadBase string) string {
	return fmt.Sprintf(`bash -o pipefail -c 'curl -fL --proto "=https" --proto-redir "=https" -H "Cache-Control: no-cache" "%s/install.sh?cache=$(date +%%s)" | sh'`, strings.TrimSuffix(downloadBase, "/downloads"))
}

func installationCommands(version, downloadBase, architecture string) string {
	return fmt.Sprintf(`VERSION=%s
ARCH=%s
DOWNLOAD_BASE='%s'
CACHE_BUST=$(date +%%s)

curl -fL --proto '=https' --proto-redir '=https' \
  -H 'Cache-Control: no-cache' \
  -o "ssha_${VERSION}_linux_${ARCH}.tar.gz" \
  "$DOWNLOAD_BASE/ssha_${VERSION}_linux_${ARCH}.tar.gz?cache=$CACHE_BUST" &&
curl -fL --proto '=https' --proto-redir '=https' \
  -H 'Cache-Control: no-cache' \
  -o "ssha_${VERSION}_SHA256SUMS" \
  "$DOWNLOAD_BASE/ssha_${VERSION}_SHA256SUMS?cache=$CACHE_BUST" &&
sha256sum --ignore-missing -c "ssha_${VERSION}_SHA256SUMS" &&
  tar -xzf "ssha_${VERSION}_linux_${ARCH}.tar.gz" ssha &&
  mkdir -p "$HOME/.local/bin" &&
  install -m 0755 ssha "$HOME/.local/bin/ssha" &&
  "$HOME/.local/bin/ssha" --version`, version, architecture, downloadBase)
}

func renderInstaller(out io.Writer, manifest update.Manifest, manifestURL string) error {
	downloadBase, err := publicDownloadBase(manifestURL)
	if err != nil {
		return err
	}
	script, err := texttemplate.New("installer").Parse(installerTemplate)
	if err != nil {
		return fmt.Errorf("parse installer: %w", err)
	}
	data := struct {
		Version      string
		Installation string
	}{
		Version:      manifest.Version,
		Installation: installationCommands(manifest.Version, downloadBase, `"$ARCH"`),
	}
	if err := script.Execute(out, data); err != nil {
		return fmt.Errorf("render installer: %w", err)
	}
	return nil
}
