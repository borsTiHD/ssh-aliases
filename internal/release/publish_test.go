package release

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// publishTree provides scripts/ci-publish-release.sh with complete assets for
// tag and a fake gh that lists PUBLISHED and records the create arguments.
func publishTree(t *testing.T, tag string) string {
	t.Helper()
	for _, tool := range []string{"bash", "sha256sum", "sort"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	root := t.TempDir()
	files := map[string]string{
		"dist/ssha_linux_amd64.tar.gz": "amd64",
		"dist/ssha_linux_arm64.tar.gz": "arm64",
		"dist/install.sh":              "VERSION=" + tag + "\n",
		"dist/version.json":            "{\n  \"version\": \"" + tag + "\",\n  \"release_url\": \"https://example.test\"\n}\n",
	}
	var checksums strings.Builder
	for path, data := range files {
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256([]byte(data)), filepath.Base(path))
	}
	files["dist/ssha_SHA256SUMS"] = checksums.String()
	files["scripts/ci-publish-release.sh"] = string(readFile(t, "../../scripts/ci-publish-release.sh"))
	files["bin/gh"] = `#!/bin/sh
if [ "$1" = api ]; then
  [ -z "${API_FAILS-}" ] || exit 1
  printf '%s' "$PUBLISHED"
  exit 0
fi
printf '%s\n' "$@" > "$GH_LOG"
`
	for path, data := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func publish(root, tag string, env ...string) (out, arguments, output string, err error) {
	cmd := exec.Command("bash", "scripts/ci-publish-release.sh", tag)
	cmd.Dir = root
	cmd.Env = append(append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"),
		"GH_REPO=owner/ssha", "GH_LOG="+filepath.Join(root, "gh.log"),
		"GITHUB_OUTPUT="+filepath.Join(root, "output")), env...)
	combined, err := cmd.CombinedOutput()
	log, _ := os.ReadFile(filepath.Join(root, "gh.log"))
	result, _ := os.ReadFile(filepath.Join(root, "output"))
	return string(combined), string(log), string(result), err
}

func TestPublishMarksOnlyTheHighestStableReleaseAsLatest(t *testing.T) {
	for _, tc := range []struct {
		name, tag, published string
		latest               bool
		flags                string
	}{
		{"first release", "v0.1.0", "", true, "--latest"},
		{"numeric order", "v0.10.0", "v0.9.0\nv0.2.0\n", true, "--latest\n--notes-start-tag\nv0.9.0"},
		{"fix for an older version", "v0.7.2", "v0.7.1\nv0.8.0\n", false, "--latest=false"},
		{"prerelease", "v0.9.0-rc.1", "v0.8.0\n", false, "--latest=false\n--prerelease\n--notes-start-tag\nv0.8.0"},
		{"other tags are ignored", "v0.8.0", "nightly\nv9.0.0-rc.1\nv0.7.1\n", true, "--latest\n--notes-start-tag\nv0.7.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, arguments, output, err := publish(publishTree(t, tc.tag), tc.tag, "PUBLISHED="+tc.published)
			if err != nil {
				t.Fatalf("publish: %v\n%s", err, out)
			}
			want := "--generate-notes\n" + tc.flags +
				"\nssha_linux_amd64.tar.gz\nssha_linux_arm64.tar.gz\nssha_SHA256SUMS\ninstall.sh\nversion.json\n"
			if !strings.HasPrefix(arguments, "release\ncreate\n"+tc.tag+"\n--verify-tag\n") || !strings.HasSuffix(arguments, want) {
				t.Errorf("gh arguments:\n%s\nwant suffix:\n%s", arguments, want)
			}
			if output != fmt.Sprintf("latest=%v\n", tc.latest) {
				t.Errorf("job output %q, want latest=%v", output, tc.latest)
			}
		})
	}
}

func TestPublishRejectsIncompleteReleases(t *testing.T) {
	const tag = "v0.8.0"
	remove := func(name string) func(string) error {
		return func(dist string) error { return os.Remove(filepath.Join(dist, name)) }
	}
	for _, tc := range []struct {
		name   string
		tag    string
		change func(dist string) error
		env    string
		want   string
	}{
		{"missing manifest", tag, remove("version.json"), "", "missing or empty: version.json"},
		{"missing installer", tag, remove("install.sh"), "", "missing or empty: install.sh"},
		{"changed archive", tag, func(dist string) error {
			return os.WriteFile(filepath.Join(dist, "ssha_linux_arm64.tar.gz"), []byte("bad"), 0644)
		}, "", "ssha_linux_arm64.tar.gz: FAILED"},
		{"other version", "v0.9.0", nil, "", "must be built for v0.9.0"},
		{"unknown release state", tag, nil, "API_FAILS=1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := publishTree(t, tag)
			if tc.change != nil {
				if err := tc.change(filepath.Join(root, "dist")); err != nil {
					t.Fatal(err)
				}
			}
			out, arguments, output, err := publish(root, tc.tag, "PUBLISHED=", tc.env)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Fatalf("got %v, %s; want failure %q", err, out, tc.want)
			}
			if arguments != "" || output != "" {
				t.Fatalf("release was created: %q, %q", arguments, output)
			}
		})
	}
}
