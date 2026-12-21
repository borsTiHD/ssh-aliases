package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var ErrNoStableRelease = errors.New("no published stable GitHub release found")

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?/[A-Za-z0-9._-]+$`)

// GitHub reads the releases of one repository. Token authenticates API
// requests only; release assets are downloaded without credentials.
type GitHub struct {
	APIURL     string
	ServerURL  string
	Repository string
	Token      string
	Client     *http.Client
}

func (g GitHub) LatestRelease(ctx context.Context) (Manifest, error) {
	if err := g.validate(); err != nil {
		return Manifest{}, err
	}
	if g.Token == "" {
		return Manifest{}, errors.New("GITHUB_TOKEN is required")
	}
	api, err := url.Parse(strings.TrimRight(g.APIURL, "/"))
	if err != nil {
		return Manifest{}, fmt.Errorf("invalid GITHUB_API_URL: %w", err)
	}
	header := http.Header{}
	header.Set("Authorization", "Bearer "+g.Token)
	header.Set("Accept", "application/vnd.github+json")
	header.Set("X-GitHub-Api-Version", "2022-11-28")

	var latest Manifest
	var latestVersion parsedVersion
	endpoint := api.String() + "/repos/" + g.Repository + "/releases?per_page=100"
	visited := make(map[string]bool)
	for page := 1; endpoint != ""; page++ {
		if visited[endpoint] {
			return Manifest{}, fmt.Errorf("invalid GitHub pagination: %q repeats", endpoint)
		}
		visited[endpoint] = true
		var releases []struct {
			TagName     string    `json:"tag_name"`
			Draft       bool      `json:"draft"`
			Prerelease  bool      `json:"prerelease"`
			PublishedAt time.Time `json:"published_at"`
			HTMLURL     string    `json:"html_url"`
		}
		headers, err := requestJSON(ctx, g.Client, endpoint, header, 8*1024*1024, &releases)
		if err != nil {
			return Manifest{}, fmt.Errorf("list GitHub releases (page %d): %w", page, err)
		}
		if releases == nil {
			return Manifest{}, errors.New("invalid GitHub releases response: expected a JSON array")
		}
		for _, release := range releases {
			version, ok := stableVersion(release.TagName)
			if !ok || release.Draft || release.Prerelease || release.PublishedAt.IsZero() ||
				release.PublishedAt.After(time.Now()) {
				continue
			}
			if err := g.validateReleaseURL(release.HTMLURL, release.TagName); err != nil {
				return Manifest{}, fmt.Errorf("release %s: %w", release.TagName, err)
			}
			if latest.Version == "" || compareNumbers(version, latestVersion) > 0 {
				latestVersion = version
				latest = Manifest{Version: release.TagName, ReleaseURL: release.HTMLURL}
			}
		}
		endpoint, err = nextPage(headers.Values("Link"), api)
		if err != nil {
			return Manifest{}, err
		}
	}
	if latest.Version == "" {
		return Manifest{}, ErrNoStableRelease
	}
	return latest, nil
}

// nextPage returns the rel="next" target of GitHub Link headers. It must stay
// on the API origin so the token is never sent to another host.
func nextPage(links []string, api *url.URL) (string, error) {
	for _, header := range links {
		for _, link := range strings.Split(header, ",") {
			target, params, ok := strings.Cut(strings.TrimSpace(link), ";")
			target = strings.TrimSpace(target)
			if !ok || !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				return "", fmt.Errorf("invalid GitHub Link header: %q", header)
			}
			if !isNextRelation(params) {
				continue
			}
			next, err := url.Parse(target[1 : len(target)-1])
			if err != nil || validateURL(next.String()) != nil ||
				next.Scheme != api.Scheme || !strings.EqualFold(next.Host, api.Host) {
				return "", fmt.Errorf("invalid GitHub pagination target: %q", target)
			}
			return next.String(), nil
		}
	}
	return "", nil
}

func isNextRelation(params string) bool {
	for _, param := range strings.Split(params, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "rel") {
			continue
		}
		for _, relation := range strings.Fields(strings.Trim(strings.TrimSpace(value), `"`)) {
			if strings.EqualFold(relation, "next") {
				return true
			}
		}
	}
	return false
}

// validateReleaseURL accepts only the release page of the tag in the
// configured repository, so version.json never links elsewhere.
func (g GitHub) validateReleaseURL(value, tag string) error {
	if err := validateURL(value); err != nil {
		return fmt.Errorf("invalid html_url: %w", err)
	}
	want := strings.TrimRight(g.ServerURL, "/") + "/" + g.Repository + "/releases/tag/" + url.PathEscape(tag)
	if !strings.EqualFold(value, want) {
		return fmt.Errorf("html_url %q is not the release page %q", value, want)
	}
	return nil
}

func (g GitHub) validate() error {
	if !repositoryPattern.MatchString(g.Repository) || strings.HasSuffix(g.Repository, "/.") ||
		strings.HasSuffix(g.Repository, "/..") {
		return errors.New("GITHUB_REPOSITORY must be set to owner/repository")
	}
	if err := validateURL(g.APIURL); err != nil {
		return fmt.Errorf("invalid GITHUB_API_URL: %w", err)
	}
	if err := validateURL(g.ServerURL); err != nil {
		return fmt.Errorf("invalid GITHUB_SERVER_URL: %w", err)
	}
	return nil
}
