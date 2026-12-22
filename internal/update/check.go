package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const checkTimeout = 2 * time.Second

type Manifest struct {
	Version    string `json:"version"`
	ReleaseURL string `json:"release_url"`
}

type Checker struct {
	URL    string
	Client *http.Client
	// CacheFile, if set, stores the latest checked manifest or a failed check.
	// Cached reuses it for TTL or, after a failure, for ErrorTTL.
	CacheFile string
	TTL       time.Duration
	ErrorTTL  time.Duration
	// Now replaces time.Now in tests.
	Now func() time.Time
}

// Enabled reports whether Check would contact the manifest endpoint for the
// installed version.
func (c Checker) Enabled(current string) bool {
	_, ok := parseVersion(current)
	return ok && c.URL != ""
}

// Check always contacts the manifest endpoint and returns the manifest if it
// is newer than current. With a CacheFile it records the result, including
// failures, but not cancellations by the caller.
func (c Checker) Check(ctx context.Context, current string) (Manifest, error) {
	latest, available, err := c.CheckLatest(ctx, current)
	if err != nil {
		return Manifest{}, err
	}
	if !available {
		return Manifest{}, nil
	}
	return latest, nil
}

// CheckLatest always contacts the manifest endpoint and returns its validated
// manifest along with whether it is newer than current. With a CacheFile it
// records the result, including failures, but not cancellations by the caller.
func (c Checker) CheckLatest(ctx context.Context, current string) (Manifest, bool, error) {
	if !c.Enabled(current) {
		return Manifest{}, false, nil
	}
	latest, err := c.fetch(ctx)
	if err != nil {
		if ctx.Err() == nil {
			_ = c.storeCache(cacheRecord{Failed: true})
		}
		return Manifest{}, false, err
	}
	_ = c.storeCache(cacheRecord{Manifest: &latest})
	return latest, newerManifest(latest, current).Version != "", nil
}

// fetch returns the validated manifest from the endpoint.
func (c Checker) fetch(ctx context.Context) (Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	var manifest Manifest
	data, err := request(ctx, c.Client, c.URL, "application/json", 16*1024)
	if err != nil {
		return Manifest{}, fmt.Errorf("fetch version manifest: %w", err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("fetch version manifest: decode JSON: %w", err)
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func validateManifest(manifest Manifest) error {
	if _, ok := stableVersion(manifest.Version); !ok {
		return fmt.Errorf("invalid stable version in manifest: %q", manifest.Version)
	}
	if err := validateURL(manifest.ReleaseURL); err != nil {
		return fmt.Errorf("invalid release URL: %w", err)
	}
	return nil
}

// newerManifest returns latest if it should replace current, otherwise an
// empty manifest. latest must be validated.
func newerManifest(latest Manifest, current string) Manifest {
	installed, ok := parseVersion(current)
	version, _ := stableVersion(latest.Version)
	if !ok {
		return Manifest{}
	}
	comparison := compareNumbers(version, installed)
	if comparison > 0 || comparison == 0 && installed.prerelease {
		return latest
	}
	return Manifest{}
}

func validateURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.Fragment != "" || strings.IndexFunc(value, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 {
		return errors.New("expected an HTTPS URL without credentials, fragment or control characters")
	}
	return nil
}

// request returns the response body of at most limit bytes. It follows HTTPS
// redirects, because GitHub serves release assets from a separate host, and
// never sends credentials.
func request(ctx context.Context, client *http.Client, endpoint, accept string, limit int64) ([]byte, error) {
	if err := validateURL(endpoint); err != nil {
		return nil, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	requestClient := *client
	requestClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return validateURL(req.URL.String())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Cache-Control", "no-cache")
	response, err := requestClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, errors.New("response exceeds size limit")
	}
	return data, nil
}
