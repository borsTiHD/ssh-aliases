package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const ciSucceeded = `{"total_count": 1, "workflow_runs": [{
  "status": "completed",
  "conclusion": "success"
}]}`

// tagRepo is a clone of a local bare repository with scripts/tag-release.sh
// on main, and a fake curl that answers the CI status request.
type tagRepo struct {
	t         *testing.T
	dir, bare string
	env       []string
}

func newTagRepo(t *testing.T, ci string, tags ...string) *tagRepo {
	t.Helper()
	for _, tool := range []string{"bash", "git", "sed", "awk", "sort"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable", tool)
		}
	}
	root := t.TempDir()
	r := &tagRepo{
		t:   t,
		dir: filepath.Join(root, "work"),
		// The path ends like a GitHub URL, so the script looks up CI.
		bare: filepath.Join(root, "github.com/owner/repo.git"),
	}
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_") {
			r.env = append(r.env, value)
		}
	}
	r.env = append(r.env,
		"PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"),
		"HOME="+root, "XDG_CONFIG_HOME=", "GIT_CONFIG_NOSYSTEM=1", "GIT_EDITOR=false",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	)
	script, err := os.ReadFile("../../scripts/tag-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "ci.json"), ci, 0644)
	writeFile(t, filepath.Join(root, "bin/curl"), "#!/bin/sh\ncat > \"$HOME/headers\"\nprintf '%s\\n' \"$*\" > \"$HOME/args\"\ncat \"$HOME/ci.json\"\n", 0755)
	writeFile(t, filepath.Join(r.dir, "scripts/tag-release.sh"), string(script), 0755)

	r.git("init", "--quiet", "--bare", "--initial-branch=main", r.bare)
	r.git("init", "--quiet", "--initial-branch=main")
	r.git("remote", "add", "origin", r.bare)
	r.git("add", ".")
	r.git("commit", "--quiet", "-m", "initial")
	for _, tag := range tags {
		r.git("tag", tag)
	}
	r.git("commit", "--quiet", "--allow-empty", "-m", "feat: next change")
	r.git("push", "--quiet", "--tags", "origin", "main")
	return r
}

func writeFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func (r *tagRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *tagRepo) run(stdin string, args ...string) (string, error) {
	cmd := exec.Command("bash", append([]string{"scripts/tag-release.sh"}, args...)...)
	cmd.Dir, cmd.Env = r.dir, r.env
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *tagRepo) tags() (local, remote string) {
	return r.git("tag"), r.git("--git-dir", r.bare, "tag")
}

func TestTagReleaseBumpsHighestStableTag(t *testing.T) {
	existing := []string{"v0.9.0", "v0.10.2", "v0.11.0-rc.1", "v1.0", "vnext"}
	for _, test := range []struct {
		bump, want string
		tags       []string
	}{
		{"patch", "v0.10.3", existing},
		{"minor", "v0.11.0", existing},
		{"major", "v1.0.0", existing},
		{"minor", "v0.1.0", nil},
	} {
		r := newTagRepo(t, ciSucceeded, test.tags...)
		out, err := r.run("y\n", test.bump)
		if err != nil {
			t.Fatalf("%s: %v\n%s", test.bump, err, out)
		}
		if got := r.git("--git-dir", r.bare, "rev-parse", test.want+"^{commit}"); got != r.git("rev-parse", "HEAD") {
			t.Errorf("%s: %s points to %s, not to HEAD", test.bump, test.want, got)
		}
		if !strings.Contains(out, "CI succeeded") {
			t.Errorf("%s: CI status was not evaluated:\n%s", test.bump, out)
		}

		// The new tag is annotated, so this also covers peeled remote tags.
		out, err = r.run("y\n", test.bump)
		if err == nil || !strings.Contains(out, "no new commits since "+test.want) {
			t.Errorf("%s: repeated release: %v\n%s", test.bump, err, out)
		}
	}
}

func TestTagReleaseNeedsConfirmation(t *testing.T) {
	r := newTagRepo(t, ciSucceeded, "v1.2.3")
	for _, test := range []struct {
		stdin, want string
		args        []string
		succeeds    bool
	}{
		{"", "Usage:", nil, true},
		{"\n", "Aborted", []string{"patch"}, false},
		{"n\n", "Aborted", []string{"patch"}, false},
		{"", "Aborted", []string{"patch"}, false},
		{"y\n", "Dry run", []string{"--dry-run", "patch"}, true},
		{"y\n", "unknown argument: v1.2.4", []string{"v1.2.4"}, false},
		{"y\n", "only one of", []string{"patch", "minor"}, false},
	} {
		out, err := r.run(test.stdin, test.args...)
		if (err == nil) != test.succeeds || !strings.Contains(out, test.want) {
			t.Errorf("%q with input %q: %v\n%s", test.args, test.stdin, err, out)
		}
		if local, remote := r.tags(); local != "v1.2.3" || remote != "v1.2.3" {
			t.Fatalf("%q with input %q changed tags: local %q, remote %q", test.args, test.stdin, local, remote)
		}
	}
}

func TestTagReleaseRejectsUnsafeState(t *testing.T) {
	commit := func(r *tagRepo) { r.git("commit", "--quiet", "--allow-empty", "-m", "local") }
	behind := func(r *tagRepo) {
		commit(r)
		r.git("push", "--quiet", "origin", "main")
		r.git("reset", "--quiet", "--hard", "HEAD~1")
		// Only the fetch in the script can reveal the missing commit.
		r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	}
	for name, test := range map[string]struct {
		ci, want string
		prepare  func(*tagRepo)
	}{
		"other branch": {ciSucceeded, "but topic is checked out", func(r *tagRepo) { r.git("switch", "--quiet", "-c", "topic") }},
		"dirty": {ciSucceeded, "uncommitted or untracked", func(r *tagRepo) {
			writeFile(r.t, filepath.Join(r.dir, "new.txt"), "", 0644)
		}},
		"behind":   {ciSucceeded, "1 commit(s) behind", behind},
		"ahead":    {ciSucceeded, "not on origin", commit},
		"diverged": {ciSucceeded, "have diverged", func(r *tagRepo) { behind(r); r.git("commit", "--quiet", "--allow-empty", "-m", "other") }},
		"leftover local tag": {ciSucceeded, "git tag -d v1.2.4", func(r *tagRepo) {
			r.git("tag", "v1.2.4")
		}},
		"CI failed":  {strings.Replace(ciSucceeded, "success", "failure", 1), "did not succeed (result: failure)", nil},
		"CI running": {`{"workflow_runs": [{"status": "in_progress", "conclusion": null}]}`, "has not finished", nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newTagRepo(t, test.ci, "v1.2.3")
			if test.prepare != nil {
				test.prepare(r)
			}
			before, _ := r.tags()
			out, err := r.run("y\n", "patch")
			if err == nil || !strings.Contains(out, test.want) {
				t.Errorf("err %v, want %q in:\n%s", err, test.want, out)
			}
			if local, remote := r.tags(); local != before || remote != "v1.2.3" {
				t.Errorf("tags changed: local %q, remote %q", local, remote)
			}
		})
	}
}

func TestTagReleaseWarnsWithoutCIStatus(t *testing.T) {
	r := newTagRepo(t, `{"total_count": 0, "workflow_runs": []}`, "v1.2.3")
	out, err := r.run("y\n", "patch")
	if err != nil || !strings.Contains(out, "CI status of") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestTagReleaseKeepsTokenOutOfArguments(t *testing.T) {
	for token, want := range map[string]string{"": "", "secret": "Authorization: Bearer secret"} {
		r := newTagRepo(t, ciSucceeded, "v1.2.3")
		r.env = append(r.env, "GITHUB_TOKEN="+token)
		out, err := r.run("", "--dry-run", "patch")
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		home := filepath.Dir(r.dir)
		if got := string(readFile(t, filepath.Join(home, "headers"))); got != want {
			t.Errorf("token %q: header %q, want %q", token, got, want)
		}
		if args := string(readFile(t, filepath.Join(home, "args"))); strings.Contains(args+out, "secret") {
			t.Errorf("token leaked: %s%s", args, out)
		}
	}
}

func TestTagReleaseRemovesLocalTagAfterRejectedPush(t *testing.T) {
	r := newTagRepo(t, ciSucceeded, "v1.2.3")
	// Like a GitHub ruleset, the hook rejects only the real push.
	writeFile(t, filepath.Join(r.bare, "hooks/pre-receive"), "#!/bin/sh\nexit 1\n", 0755)
	out, err := r.run("y\n", "patch")
	if err == nil || !strings.Contains(out, "the local tag was removed again") {
		t.Fatalf("%v\n%s", err, out)
	}
	if local, remote := r.tags(); local != "v1.2.3" || remote != "v1.2.3" {
		t.Fatalf("tags changed: local %q, remote %q", local, remote)
	}
}
