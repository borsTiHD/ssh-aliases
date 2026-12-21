package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func release(tag, extra string) string {
	return fmt.Sprintf(`{"tag_name":%q,"published_at":"2026-01-01T00:00:00Z","html_url":"https://github.example/owner/ssha/releases/tag/%s"%s}`, tag, tag, extra)
}

func TestLatestReleaseUsesHighestStableAcrossPages(t *testing.T) {
	calls := 0
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test-token" ||
			r.Header.Get("Accept") != "application/vnd.github+json" ||
			r.Header.Get("X-GitHub-Api-Version") == "" {
			t.Errorf("unexpected API headers: %v", r.Header)
		}
		switch {
		case r.URL.Path == "/api/repos/owner/ssha/releases" && r.URL.Query().Get("per_page") == "100":
			// GitHub links follow-up pages through the numeric repository ID.
			w.Header().Set("Link", `<`+server.URL+`/api/repositories/7/releases?per_page=100&page=2>; rel="next", <`+server.URL+`/api/repositories/7/releases?per_page=100&page=2>; rel="last"`)
			fmt.Fprint(w, "["+strings.Join([]string{
				release("v1.0.0", ""),
				release("v99.0.0-rc.1", ""),
				release("v98.0.0", `,"prerelease":true`),
				release("v100.0.0", `,"draft":true,"published_at":null`),
				release("v101.0.0", `,"published_at":"2999-01-01T00:00:00Z"`),
				release("v01.0.0", ""),
				release("v1.9.0", ""),
			}, ",")+"]")
		case r.URL.Path == "/api/repositories/7/releases" && r.URL.Query().Get("page") == "2":
			w.Header().Set("Link", `<`+server.URL+`/api/repositories/7/releases?per_page=100&page=1>; rel="prev"`)
			fmt.Fprint(w, "["+release("v1.10.0", "")+","+release("v1.2.0", "")+","+release("v0.1.0", "")+"]")
		default:
			t.Errorf("unexpected API request: %s", r.URL)
		}
	}))
	defer server.Close()
	github := GitHub{
		APIURL: server.URL + "/api", ServerURL: "https://github.example", Repository: "owner/ssha",
		Token: "test-token", Client: server.Client(),
	}
	// Re-running an older tag must still publish the highest stable release.
	for range 2 {
		got, err := github.LatestRelease(context.Background())
		want := Manifest{Version: "v1.10.0", ReleaseURL: "https://github.example/owner/ssha/releases/tag/v1.10.0"}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	}
	if calls != 4 {
		t.Fatalf("API calls: %d; expected pagination on every run", calls)
	}
}

func TestLatestReleaseErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body, link string
		status           int
	}{
		{"no releases", `[]`, "", 200},
		{"prereleases only", `[` + release("v1.0.0", `,"prerelease":true`) + `]`, "", 200},
		{"drafts only", `[` + release("v1.0.0", `,"draft":true`) + `]`, "", 200},
		{"unauthorized", `{}`, "", 401},
		{"bad JSON", `<html>Login</html>`, "", 200},
		{"null response", `null`, "", 200},
		{"foreign release URL", `[{"tag_name":"v1.0.0","published_at":"2026-01-01T00:00:00Z","html_url":"https://evil.example/owner/ssha/releases/tag/v1.0.0"}]`, "", 200},
		{"other repository", `[{"tag_name":"v1.0.0","published_at":"2026-01-01T00:00:00Z","html_url":"https://github.example/other/ssha/releases/tag/v1.0.0"}]`, "", 200},
		{"repeating page", `[` + release("v1.0.0", "") + `]`, "self", 200},
		{"foreign next page", `[` + release("v1.0.0", "") + `]`, `<https://evil.example/releases?page=2>; rel="next"`, 200},
		{"insecure next page", `[` + release("v1.0.0", "") + `]`, `<http://127.0.0.1/releases?page=2>; rel="next"`, 200},
		{"malformed link", `[` + release("v1.0.0", "") + `]`, `next-page`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				link := tc.link
				if link == "self" {
					link = `<` + server.URL + r.URL.String() + `>; rel="next"`
				}
				w.Header().Set("Link", link)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			github := GitHub{APIURL: server.URL, ServerURL: "https://github.example", Repository: "owner/ssha", Token: "secret", Client: server.Client()}
			if _, err := github.LatestRelease(context.Background()); err == nil {
				t.Fatal("API failure was ignored")
			}
		})
	}
	for _, repository := range []string{"", "owner", "owner/", "/ssha", "owner/ssha/extra", "owner/..", "-owner/ssha"} {
		github := GitHub{APIURL: "https://api.example", ServerURL: "https://github.example", Repository: repository, Token: "secret"}
		_, err := github.LatestRelease(context.Background())
		if err == nil || !strings.Contains(err.Error(), "GITHUB_REPOSITORY") {
			t.Errorf("repository %q: %v", repository, err)
		}
	}
	_, err := (GitHub{APIURL: "https://api.example", ServerURL: "https://github.example", Repository: "owner/ssha"}).LatestRelease(context.Background())
	if err == nil || !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Fatalf("missing token: %v", err)
	}
}
