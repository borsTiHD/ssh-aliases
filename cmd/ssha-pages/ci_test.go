package main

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

func TestReleaseWorkflowPermissions(t *testing.T) {
	workflows := readWorkflows(t)
	if !strings.Contains(workflows["ci.yml"], "\npermissions:\n  contents: read\n") {
		t.Error("ci.yml must default to read-only contents permission")
	}
	release := workflows["release.yml"]
	if !strings.Contains(release, "\npermissions: {}\n") {
		t.Fatal("release.yml must grant no default permissions")
	}
	for name, job := range workflowJobs(t, release) {
		if !strings.Contains(job, "\n    permissions:\n") {
			t.Errorf("job %s must declare its permissions", name)
		}
		if strings.Contains(job, "contents: write") != (name == "release") {
			t.Errorf("job %s: only release may write repository contents", name)
		}
		deploys := name == "pages" || name == "bootstrap"
		for _, permission := range []string{"pages: write", "id-token: write", "actions/deploy-pages@", "name: github-pages"} {
			if strings.Contains(job, permission) != deploys {
				t.Errorf("job %s: only pages and bootstrap may use %q", name, permission)
			}
		}
	}
}

func TestDocumentationCIIsReleaseOnlyAndComposesOneSite(t *testing.T) {
	release := readWorkflows(t)["release.yml"]
	jobs := workflowJobs(t, release)
	if !strings.Contains(jobs["build"], `if [[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then`+"\n"+`            echo "stable=true"`) {
		t.Fatal("build must mark only vMAJOR.MINOR.PATCH tags as stable")
	}
	for name, needs := range map[string]string{
		"docs-input": "needs: [build, release]",
		"docs-build": "needs: [build, docs-input]",
		"pages":      "needs: [build, docs-build]",
	} {
		job := jobs[name]
		if !strings.Contains(job, "\n    if: needs.build.outputs.stable == 'true'\n") {
			t.Errorf("%s must run only for stable release tags", name)
		}
		if !strings.Contains(job, "\n    "+needs+"\n") {
			t.Errorf("%s must keep the chain docs-input -> docs-build -> pages: %s", name, needs)
		}
	}
	if !strings.Contains(jobs["check"], "if: github.event_name == 'push' && github.ref_type == 'tag'") {
		t.Error("release jobs must only run for pushed tags")
	}
	if !strings.Contains(jobs["bootstrap"], "if: github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main'") {
		t.Error("bootstrap must only run manually on main")
	}
	if !strings.Contains(jobs["docs-build"], "bun install --frozen-lockfile") {
		t.Error("docs-build must use the locked dependencies")
	}
	for _, name := range []string{"pages", "bootstrap"} {
		if !strings.Contains(jobs[name], "\n    concurrency:\n      group: pages\n      cancel-in-progress: false\n") {
			t.Errorf("%s must share the non-cancelling pages concurrency group", name)
		}
	}
	for _, name := range []string{"pages", "bootstrap"} {
		job := jobs[name]
		artifact := "github-pages-${{ github.run_attempt }}"
		if !strings.Contains(job, "name: "+artifact) || !strings.Contains(job, "artifact_name: "+artifact) ||
			!strings.Contains(job, "name: Wait for Pages artifact") || !strings.Contains(job, "actions: read") {
			t.Errorf("%s must deploy a per-attempt artifact only after it is listed", name)
		}
	}
	for name, job := range jobs {
		if strings.Contains(job, "go run ./cmd/ssha-pages") && !strings.Contains(job, "GITHUB_TOKEN: ${{ github.token }}") {
			t.Errorf("%s must pass GITHUB_TOKEN explicitly to ssha-pages", name)
		}
	}
}
