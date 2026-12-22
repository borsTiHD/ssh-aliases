// Package release tests the release scripts, workflows and website commands.
package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func readWorkflows(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	workflows := make(map[string]string)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		workflows[filepath.Base(path)] = string(data)
	}
	return workflows
}

// workflowJobs splits the jobs section of a workflow into one block per job.
func workflowJobs(t *testing.T, workflow string) map[string]string {
	t.Helper()
	_, section, ok := strings.Cut(workflow, "\njobs:\n")
	if !ok {
		t.Fatal("workflow has no jobs section")
	}
	jobs := make(map[string]string)
	name := ""
	for _, line := range strings.Split(section, "\n") {
		if match := regexp.MustCompile(`^  ([A-Za-z0-9_-]+):$`).FindStringSubmatch(line); match != nil {
			name = match[1]
		}
		if name != "" {
			jobs[name] += line + "\n"
		}
	}
	return jobs
}

// TestWorkflowActionsArePinned keeps every action on a full commit SHA with
// its release as comment, and the toolchains on the versions in .tool-versions.
func TestWorkflowActionsArePinned(t *testing.T) {
	pinned := regexp.MustCompile(`^([A-Za-z0-9-]+/[A-Za-z0-9._-]+(?:/[A-Za-z0-9._/-]+)?)@([0-9a-f]{40}) # v[0-9]+\.[0-9]+\.[0-9]+$`)
	local := regexp.MustCompile(`^\./\.github/workflows/[a-z-]+\.yml$`)
	uses := regexp.MustCompile(`(?m)^[ \t-]*uses:[ \t]*(.*?)[ \t]*$`)
	versions := make(map[string]string)
	for name, workflow := range readWorkflows(t) {
		for _, match := range uses.FindAllStringSubmatch(workflow, -1) {
			if local.MatchString(match[1]) {
				continue
			}
			action := pinned.FindStringSubmatch(match[1])
			if action == nil {
				t.Errorf("%s: %q must use owner/repo@<40-hex commit SHA> # vMAJOR.MINOR.PATCH", name, match[1])
				continue
			}
			if previous, ok := versions[action[1]]; ok && previous != match[1] {
				t.Errorf("%s: %s is pinned to different commits: %q and %q", name, action[1], previous, match[1])
			}
			versions[action[1]] = match[1]
		}
		for _, setup := range []struct{ action, input string }{
			{"actions/setup-go", "go-version-file: .tool-versions"},
			{"oven-sh/setup-bun", "bun-version-file: .tool-versions"},
		} {
			for _, step := range strings.Split(workflow, "- uses: ")[1:] {
				if strings.HasPrefix(step, setup.action+"@") && !strings.Contains(step, setup.input) {
					t.Errorf("%s: %s must read its version with %q", name, setup.action, setup.input)
				}
			}
		}
	}

	toolVersions, err := os.ReadFile("../../.tool-versions")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"golang", "bun"} {
		if !regexp.MustCompile(`(?m)^` + tool + `[ \t]+[0-9]+\.[0-9]+\.[0-9]+$`).Match(toolVersions) {
			t.Errorf(".tool-versions must pin %s to MAJOR.MINOR.PATCH", tool)
		}
	}
	bun := regexp.MustCompile(`(?m)^bun[ \t]+(\S+)$`).FindSubmatch(toolVersions)
	packageJSON, err := os.ReadFile("../../package.json")
	if err != nil {
		t.Fatal(err)
	}
	if bun == nil || !strings.Contains(string(packageJSON), `"packageManager": "bun@`+string(bun[1])+`"`) {
		t.Error("package.json packageManager must match bun in .tool-versions")
	}
}

// TestWorkflowsAvoidExpressionInjection requires untrusted values such as tag
// names to reach scripts through env instead of ${{ }} in run blocks.
func TestWorkflowsAvoidExpressionInjection(t *testing.T) {
	run := regexp.MustCompile(`^( *)(- )?run:[ \t]*(.*)$`)
	for name, workflow := range readWorkflows(t) {
		block := -1
		for number, line := range strings.Split(workflow, "\n") {
			indent := len(line) - len(strings.TrimLeft(line, " "))
			if block >= 0 && (strings.TrimSpace(line) == "" || indent > block) {
				if strings.Contains(line, "${{") {
					t.Errorf("%s:%d: expression in run block", name, number+1)
				}
				continue
			}
			block = -1
			if match := run.FindStringSubmatch(line); match != nil {
				if strings.Contains(match[3], "${{") {
					t.Errorf("%s:%d: expression in run command", name, number+1)
				}
				block = len(match[1]) + len(match[2])
			}
		}
	}
}

func TestWorkflowPermissions(t *testing.T) {
	workflows := readWorkflows(t)
	if !strings.Contains(workflows["ci.yml"], "\npermissions:\n  contents: read\n") {
		t.Error("ci.yml must default to read-only contents permission")
	}
	for _, workflow := range []string{"release.yml", "pages.yml"} {
		if !strings.Contains(workflows[workflow], "\npermissions: {}\n") {
			t.Errorf("%s must grant no default permissions", workflow)
		}
		for name, job := range workflowJobs(t, workflows[workflow]) {
			id := workflow + "/" + name
			if !strings.Contains(job, "\n    permissions:\n") {
				t.Errorf("job %s must declare its permissions", id)
			}
			if strings.Contains(job, "contents: write") != (id == "release.yml/release") {
				t.Errorf("job %s: only the release job may write repository contents", id)
			}
			// The caller must grant what the deploy job of pages.yml needs.
			deploys := id == "release.yml/pages" || id == "pages.yml/deploy"
			for _, permission := range []string{"pages: write", "id-token: write"} {
				if strings.Contains(job, permission) != deploys {
					t.Errorf("job %s: only Pages deployment may use %q", id, permission)
				}
			}
		}
	}
}

func TestPagesFollowOnlyTheVerifiedLatestRelease(t *testing.T) {
	workflows := readWorkflows(t)
	release := workflowJobs(t, workflows["release.yml"])
	for name, want := range map[string]string{
		"build":   "needs: check",
		"release": "needs: build",
		"verify":  "needs: release\n    if: needs.release.outputs.latest == 'true'",
		"pages":   "needs: verify",
	} {
		if !strings.Contains(release[name], "\n    "+want+"\n") {
			t.Errorf("release.yml/%s must declare %q", name, want)
		}
	}
	pages := workflowJobs(t, workflows["pages.yml"])
	if !strings.Contains(pages["build"], "if: github.ref_type == 'tag' || github.ref == 'refs/heads/main'") {
		t.Error("the website must only be built from tags or main")
	}
	for _, text := range []string{
		"\n    concurrency:\n      group: pages\n      cancel-in-progress: false\n",
		"name: Reject older release tags\n        if: github.ref_type == 'tag'\n",
		"PAGES_ARTIFACT: ${{ needs.build.outputs.artifact }}",
		"artifact_name: ${{ needs.build.outputs.artifact }}",
	} {
		if !strings.Contains(pages["deploy"], text) {
			t.Errorf("pages.yml/deploy is missing %q", text)
		}
	}
}
