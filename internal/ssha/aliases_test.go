package ssha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

// aliasConfig is the XDG config directory App{Home: home} uses by default.
func aliasConfig(home string) string {
	return filepath.Join(home, ".config")
}

// aliasPath returns an alias source path below home's default ssha directory.
func aliasPath(home, name string) string {
	return filepath.Join(aliasConfig(home), "ssha", filepath.FromSlash(name))
}

func TestResolveTarget(t *testing.T) {
	for target, want := range map[string]string{
		"server-a": "server-a", "root@server-a": "server-a",
		"user+ssh@web_1.example": "web_1.example", "127.0.0.1": "127.0.0.1",
		"list": "list", "host..name": "host..name",
	} {
		t.Run(target, func(t *testing.T) {
			got, err := resolveTarget(target)
			if err != nil || got != want {
				t.Fatalf("got %q, %v; want %q", got, err, want)
			}
		})
	}
	for _, target := range []string{
		"", ".", "..", "../host", "user@..", "-oProxyCommand=bad", "-host",
		"user@-host", "-user@host", "@host", "user@", "a@b@host",
		"user name@host", "user;echo@host", "host:22", "[::1]", "::1",
		"ssh://host", "ho st", "host\n", "höst", "host/dir", "host'bad",
		"$(touch bad)", "user\\@host",
	} {
		t.Run(target, func(t *testing.T) {
			if _, err := resolveTarget(target); err == nil {
				t.Fatalf("accepted invalid target %q", target)
			}
		})
	}
}

func TestBuildAliases(t *testing.T) {
	home := t.TempDir()
	put(t, aliasPath(home, "local"), "LOCAL_ONLY")
	put(t, aliasPath(home, "shared"), "alias x='shared'")
	put(t, aliasPath(home, "remote/common"), "alias x='common'\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias x='host'")
	got, err := buildAliases(aliasConfig(home), "web-1")
	if err != nil {
		t.Fatal(err)
	}
	want := "[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n\nalias x='shared'\n\nalias x='common'\n\nalias x='host'\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestHostPatternMatching(t *testing.T) {
	for _, test := range []struct {
		pattern, host string
		want          bool
	}{
		{"web-*", "web-1", true},
		{"web-*", "web-", true},
		{"web-?", "web-1", true},
		{"web-?", "web-12", false},
		{"*", "web-1", true},
		{"*", "", true},
		{"web-1", "web-1", true},
		{"web-1", "web-2", false},
	} {
		if got := matchHostPattern(test.pattern, test.host); got != test.want {
			t.Errorf("matchHostPattern(%q, %q) = %t; want %t",
				test.pattern, test.host, got, test.want)
		}
	}

	for _, pattern := range []string{"*", "?", "web-*", "web-?", "web-**"} {
		if !validHostPattern(pattern) {
			t.Errorf("validHostPattern(%q) = false", pattern)
		}
	}
	for _, pattern := range []string{"", "web", "-web-*", "web-[ab]", "!web-*", `web-\*`, "web/*", "web-ä*"} {
		if validHostPattern(pattern) {
			t.Errorf("validHostPattern(%q) = true", pattern)
		}
	}
}

func TestExactHostFileNameIsNotAPrefixPattern(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "remote/hosts/web-*"), "alias x='pattern'\n")
	put(t, aliasPath(home, "remote/hosts/web"), "alias x='exact'\n")

	paths, err := sourcePaths(config, "web", false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths[len(paths)-1].name, "ssha/remote/hosts/web"; got != want {
		t.Fatalf("last source %q; want exact host file %q", got, want)
	}
	for _, path := range paths {
		if path.name == "ssha/remote/hosts/web-*" {
			t.Fatalf("web-* unexpectedly matched host web: %#v", paths)
		}
	}
	paths, err = sourcePaths(config, "web-1", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if path.name == "ssha/remote/hosts/web" {
			t.Fatalf("exact host file web unexpectedly matched web-1: %#v", paths)
		}
	}
	if got, want := paths[len(paths)-1].name, "ssha/remote/hosts/web-1"; got != want {
		t.Fatalf("last source %q; want exact host file %q", got, want)
	}
}

func TestHostAliasPatternsLoadBeforeExactHostFile(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "shared"), "alias winner='shared'\n")
	put(t, aliasPath(home, "remote/common"), "alias winner='common'\n")
	put(t, aliasPath(home, "remote/hosts/web-**"), "alias winner='web-**'\n")
	put(t, aliasPath(home, "remote/hosts/*"), "alias winner='*'\n")
	patternTarget := filepath.Join(home, "dotfiles", "web-prefix")
	put(t, patternTarget, "alias winner='web-*'\n")
	if err := os.Symlink(patternTarget, aliasPath(home, "remote/hosts/web-*")); err != nil {
		t.Fatal(err)
	}
	put(t, aliasPath(home, "remote/hosts/web-?"), "alias winner='web-?'\n")
	put(t, aliasPath(home, "remote/hosts/db-*"), "alias winner='unmatched'\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias winner='exact'\n")
	valid, patterns, _, err := hostFiles(config)
	if err != nil || !slices.Equal(valid, []string{"web-1"}) ||
		!slices.Equal(patterns, []string{"*", "db-*", "web-*", "web-**", "web-?"}) {
		t.Fatalf("host files %q, patterns %q, error %v", valid, patterns, err)
	}
	if matches := matchingHostPatterns(patterns, "web-1"); !slices.Equal(matches, []string{"web-**", "*", "web-*", "web-?"}) {
		t.Fatalf("matched patterns %q", matches)
	}

	wantSources := []string{
		"ssha/shared",
		"ssha/remote/common",
		"ssha/remote/hosts/web-**",
		"ssha/remote/hosts/*",
		"ssha/remote/hosts/web-*",
		"ssha/remote/hosts/web-?",
		"ssha/remote/hosts/web-1",
	}
	paths, err := sourcePaths(config, "web-1", false)
	if err != nil {
		t.Fatal(err)
	}
	var gotSources []string
	for _, path := range paths {
		gotSources = append(gotSources, path.name)
	}
	if !slices.Equal(gotSources, wantSources) {
		t.Fatalf("source order %q; want %q", gotSources, wantSources)
	}

	aliases, err := buildAliases(config, "web-1")
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{
		"alias winner='web-**'",
		"alias winner='*'",
		"alias winner='web-*'",
		"alias winner='web-?'",
		"alias winner='exact'",
	}
	position := 0
	for _, definition := range wantOrder {
		index := strings.Index(string(aliases[position:]), definition)
		if index < 0 {
			t.Fatalf("missing or out-of-order definition %q in:\n%s", definition, aliases)
		}
		position += index + len(definition)
	}

	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, "web-1"); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != len(wantSources) {
		t.Fatalf("sources %#v; want %q", result.Sources, wantSources)
	}
	for i, source := range result.Sources {
		if source.Path != wantSources[i] || source.LoadPosition != i+1 {
			t.Fatalf("source %d = %#v; want path %q and load position %d",
				i, source, wantSources[i], i+1)
		}
	}
	if len(result.Overrides) != 1 || result.Overrides[0].Winner.Path != "ssha/remote/hosts/web-1" {
		t.Fatalf("exact host file did not win: %#v", result.Overrides)
	}
	if len(result.PatternFiles) != 0 || len(result.HostFiles) != 0 {
		t.Fatalf("host-specific JSON must not include overview file lists: %#v", result)
	}

	var overview bytes.Buffer
	if err := listAliasesJSON(&overview, config, ""); err != nil {
		t.Fatal(err)
	}
	var overviewResult aliasListJSON
	if err := json.Unmarshal(overview.Bytes(), &overviewResult); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(overviewResult.HostFiles, valid) ||
		!slices.Equal(overviewResult.PatternFiles, patterns) {
		t.Fatalf("overview host files %q, patterns %q", overviewResult.HostFiles, overviewResult.PatternFiles)
	}
	var text bytes.Buffer
	if err := listAliases(&text, config, ""); err != nil {
		t.Fatal(err)
	}
	patternSection := text.String()
	if index := strings.Index(patternSection, "=== Available host-specific patterns ===\n"); index >= 0 {
		patternSection = patternSection[index:]
	} else {
		t.Fatal("pattern section missing from text overview")
	}
	for _, name := range patterns {
		if !strings.Contains(patternSection, "\n  "+name+"\n") {
			t.Errorf("pattern %q missing from text overview:\n%s", name, &text)
		}
	}
}

func TestCommonHostLoadsCommonAndHostFile(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "shared"), "alias x='shared'\n")
	put(t, aliasPath(home, "remote/common"), "alias y='common'\n")
	put(t, aliasPath(home, "remote/hosts/common"), "alias y='host'\n")
	got, err := buildAliases(config, "common")
	want := "[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n\nalias x='shared'\n\nalias y='common'\n\nalias y='host'\n"
	if err != nil || string(got) != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	var text bytes.Buffer
	if err := listAliases(&text, config, "common"); err != nil {
		t.Fatal(err)
	}
	if strings.Count(text.String(), "=== ssha/remote/common ") != 1 || strings.Count(text.String(), "=== ssha/remote/hosts/common ") != 1 ||
		!strings.Contains(text.String(), "'y': ssha/remote/common -> ssha/remote/hosts/common") {
		t.Fatalf("common sources or override missing:\n%s", &text)
	}
	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, "common"); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 3 || len(result.Overrides) != 1 ||
		result.Overrides[0].Winner != (aliasJSONLocation{Path: "ssha/remote/hosts/common", Line: 1}) {
		t.Fatalf("unexpected JSON listing: %s", &encoded)
	}
	if valid, _, _, err := hostFiles(config); err != nil || !slices.Equal(valid, []string{"common"}) {
		t.Fatalf("host files %q, %v", valid, err)
	}
}

func TestOptionalSourcesAndReadErrors(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	got, err := buildAliases(config, "absent")
	if err != nil || string(got) != "[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n" {
		t.Fatalf("empty sources: %q, %v", got, err)
	}
	// A directory produces a real read error even when the test runs as root.
	if err := os.MkdirAll(aliasPath(home, "shared"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := buildAliases(config, "host"); err == nil {
		t.Fatal("read error ignored")
	}
	if err := listAliases(&bytes.Buffer{}, config, ""); err == nil {
		t.Fatal("list read error ignored")
	}
}

func TestSourcePermissionError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read files without read permission")
	}
	home := t.TempDir()
	path := aliasPath(home, "shared")
	put(t, path, "alias x='private'")
	if err := os.Chmod(path, 0000); err != nil {
		t.Fatal(err)
	}
	if _, err := buildAliases(aliasConfig(home), "host"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error, got %v", err)
	}
}

func TestNoAliasExecution(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	marker := filepath.Join(home, "executed")
	put(t, aliasPath(home, "shared"), "touch "+shellQuote(marker)+"\n"+
		"alias danger='$(touch "+shellQuote(marker)+")'\n"+
		"danger() {\n  touch "+shellQuote(marker)+"\n}\n")
	if _, err := buildAliases(config, "host"); err != nil {
		t.Fatal(err)
	}
	if err := listAliases(&bytes.Buffer{}, config, "host"); err != nil {
		t.Fatal(err)
	}
	if err := listAliasesJSON(&bytes.Buffer{}, config, "host"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("alias source executed: %v", err)
	}
}

func TestScanFunctionDefinitions(t *testing.T) {
	content := strings.Join([]string{
		"one() { :; }",
		"two () { :; }",
		"function three { :; }",
		"function four() { :; }",
		"five() # declaration comment",
		"  # keep waiting for the brace",
		"",
		"{ :; }",
		"  :",
		"}",
		"function six",
		"  { # brace comment",
		"  :",
		"}",
		"# ignored() { :; }",
		`printf '%s\n' 'quoted() {'`,
		"invalid.name() { :; }",
		"function invalid.name { :; }",
		"unfinished()",
		"not-a-brace",
	}, "\n")

	got := scanFunctionDefinitions([]byte(content))
	var namesAndLines []string
	for _, definition := range got {
		namesAndLines = append(namesAndLines, fmt.Sprintf("%s:%d", definition.name, definition.line))
	}
	want := []string{"one:1", "two:2", "three:3", "four:4", "five:5", "six:11"}
	if !slices.Equal(namesAndLines, want) {
		t.Fatalf("function definitions %q; want %q", namesAndLines, want)
	}
}

func requireListingContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func hasJSONDefinition(definitions []aliasJSONAlias, name, context string) bool {
	for _, definition := range definitions {
		if definition.Name == name && definition.Context == context {
			return true
		}
	}
	return false
}

func jsonOverrideNamed(overrides []aliasJSONOverride, name string) *aliasJSONOverride {
	for i := range overrides {
		if overrides[i].Name == name {
			return &overrides[i]
		}
	}
	return nil
}

func TestListFunctionsAndOverrides(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "local"),
		"alias deploy='local alias'\ndeploy() { :; }\n")
	put(t, aliasPath(home, "shared"),
		"alias shared-alias='shared'\nshared-only() { :; }\ndeploy()\n{\n  :\n}\n")
	put(t, aliasPath(home, "remote/common"),
		"deploy() { :; }\nfunction common-only { :; }\n")
	put(t, aliasPath(home, "remote/hosts/web-*"),
		"function deploy { :; }\npattern-only() { :; }\n")
	put(t, aliasPath(home, "remote/hosts/web-1"),
		"function deploy() { :; }\nalias deploy='host alias'\n")
	put(t, aliasPath(home, "remote/hosts/unselected"),
		"unselected() { :; }\n")

	var text bytes.Buffer
	if err := listAliases(&text, config, "web-1"); err != nil {
		t.Fatal(err)
	}
	requireListingContains(t, text.String(),
		"Aliases:\n",
		"alias shared-alias='shared'",
		"\nFunctions:\n",
		"  deploy (line 3)",
		"  common-only (line 2)",
		"'deploy': ssha/shared -> ssha/remote/common -> ssha/remote/hosts/web-* -> ssha/remote/hosts/web-1 (last definition wins within its context)",
	)
	if strings.Contains(text.String(), "unselected()") || strings.Contains(text.String(), "ssha/local") {
		t.Fatalf("host listing included unrelated functions or local source:\n%s", &text)
	}

	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, "web-1"); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 {
		t.Fatalf("unexpected schema version: %d", result.SchemaVersion)
	}
	if len(result.Functions) != 7 {
		t.Fatalf("unexpected function JSON: %s", &encoded)
	}
	if !hasJSONDefinition(result.Aliases, "deploy", "remote") ||
		!hasJSONDefinition(result.Functions, "deploy", "remote") {
		t.Fatalf("alias/function name collision was not retained independently: %s", &encoded)
	}
	deployOverride := jsonOverrideNamed(result.FunctionOverrides, "deploy")
	if deployOverride == nil || len(deployOverride.Definitions) != 4 ||
		deployOverride.Winner != (aliasJSONLocation{Path: "ssha/remote/hosts/web-1", Line: 1}) {
		t.Fatalf("unexpected function override: %#v", deployOverride)
	}
	if override := jsonOverrideNamed(result.Overrides, "deploy"); override != nil {
		t.Fatalf("alias/function collision produced an alias override: %#v", override)
	}
}

func TestListFunctionsOverviewKeepsContextsSeparate(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "local"), "shared-name() { :; }\n")
	put(t, aliasPath(home, "shared"), "shared-name() { :; }\n")
	put(t, aliasPath(home, "remote/common"), "shared-name() { :; }\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "host-only() { :; }\n")

	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, ""); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Functions) != 4 {
		t.Fatalf("overview functions %#v; host-specific source should not be read", result.Functions)
	}
	if len(result.FunctionOverrides) != 2 {
		t.Fatalf("overview function overrides %#v; want one per context", result.FunctionOverrides)
	}
	for _, override := range result.FunctionOverrides {
		if override.Name != "shared-name" || len(override.Definitions) != 2 {
			t.Fatalf("unexpected overview function override: %#v", override)
		}
	}
	for _, function := range result.Functions {
		if function.Name == "host-only" {
			t.Fatalf("overview included host-only function: %#v", function)
		}
	}
}

// fakeDoctorSSH puts an ssh on PATH whose "ssh -G" reports a configuration
// without multiplexing, so doctor tests do not depend on the developer's
// own SSH configuration. It records its arguments in the returned file.
func fakeDoctorSSH(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	args := filepath.Join(bin, "args")
	put(t, filepath.Join(bin, "ssh"), `#!/bin/sh
printf '%s\n' "$@" >> "$SSH_ARGS_FILE"
[ "$1" = -G ] || exit 95
printf "${SSH_G_OUTPUT:-controlmaster false\ncontrolpersist no\n}"
exit "${SSH_G_STATUS:-0}"
`)
	if err := os.Chmod(filepath.Join(bin, "ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("SSH_ARGS_FILE", args)
	t.Setenv("SSH_G_OUTPUT", "")
	t.Setenv("SSH_G_STATUS", "0")
	return args
}

func TestDoctorReportsSSHMultiplexing(t *testing.T) {
	for _, tc := range []struct {
		output, status, want string
	}{
		{`controlmaster false\ncontrolpersist no\n`, "0", "INFO  ssh multiplexing: not enabled; upload and session authenticate separately"},
		{`controlmaster auto\ncontrolpersist 600\n`, "0", "INFO  ssh multiplexing: not enabled"},
		{`controlmaster true\ncontrolpath /cm\ncontrolpersist 600\n`, "0", "INFO  ssh multiplexing: ControlMaster yes does not reuse connections; use auto"},
		{`controlmaster ask\ncontrolpath /cm\ncontrolpersist no\n`, "0", "INFO  ssh multiplexing: ControlMaster ask does not reuse connections"},
		{`controlmaster auto\ncontrolpath /cm\ncontrolpersist no\n`, "0", "INFO  ssh multiplexing: ControlPersist is off; the upload connection closes before the session starts"},
		{`controlmaster autoask\ncontrolpath /cm\ncontrolpersist 600\n`, "0", "OK  ssh multiplexing: upload and session share one connection (ControlPersist 600s)"},
		{`controlmaster auto\ncontrolpath /cm\ncontrolpersist yes\n`, "0", "OK  ssh multiplexing: upload and session share one connection (ControlPersist yes)"},
		{``, "255", "FAIL  ssh multiplexing: could not evaluate the SSH configuration (ssh -G failed)"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			args := fakeDoctorSSH(t)
			t.Setenv("SSH_G_OUTPUT", tc.output)
			t.Setenv("SSH_G_STATUS", tc.status)
			var stderr bytes.Buffer
			err := (App{Home: t.TempDir(), Err: &stderr}).Run(context.Background(), []string{"doctor", "root@web-1"})
			failed := strings.HasPrefix(tc.want, "FAIL")
			if (err != nil) != failed || !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("got %v, report:\n%s", err, &stderr)
			}
			if !failed && !strings.Contains(stderr.String(), "Result: all checks passed") {
				t.Fatalf("informational result counted as a problem:\n%s", &stderr)
			}
			if got := read(t, args); got != "-G\nroot@web-1\n" {
				t.Fatalf("ssh arguments %q", got)
			}
		})
	}
	args := fakeDoctorSSH(t)
	var stderr bytes.Buffer
	if err := (App{Home: t.TempDir(), Err: &stderr}).Run(context.Background(), []string{"doctor"}); err != nil {
		t.Fatalf("doctor without target: %v\n%s", err, &stderr)
	}
	if _, err := os.Stat(args); !os.IsNotExist(err) || strings.Contains(stderr.String(), "multiplexing") {
		t.Fatalf("doctor without target evaluated SSH configuration: %v\n%s", err, &stderr)
	}
}

func TestDoctorAliasSourcesAreReadOnlyAndOrdered(t *testing.T) {
	fakeDoctorSSH(t)
	home := t.TempDir()
	marker := filepath.Join(home, "executed")
	startupMarker := filepath.Join(home, "startup-executed")
	startupFile := filepath.Join(home, "bash-env")
	put(t, startupFile, "touch "+shellQuote(startupMarker)+"\n")
	t.Setenv("BASH_ENV", startupFile)
	put(t, aliasPath(home, "shared"), "touch "+shellQuote(marker)+"\nalias x='shared'\n")
	put(t, aliasPath(home, "remote/common"), "alias x='common'\n")
	put(t, aliasPath(home, "remote/hosts/web-**"), "alias x='web-**'\n")
	put(t, aliasPath(home, "remote/hosts/*"), "alias x='*'\n")
	put(t, aliasPath(home, "remote/hosts/web-*"), "alias x='web-*'\n")
	put(t, aliasPath(home, "remote/hosts/web-?"), "alias x='web-?'\n")
	put(t, aliasPath(home, "remote/hosts/other-*"), "alias x='unmatched'\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias x='host'\n")
	var stderr bytes.Buffer
	err := (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "root@web-1"})
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, &stderr)
	}
	text := stderr.String()
	ordered := []string{
		"ssha/shared:",
		"ssha/remote/common:",
		"ssha/remote/hosts/web-**:",
		"ssha/remote/hosts/*:",
		"ssha/remote/hosts/web-*:",
		"ssha/remote/hosts/web-?:",
		"ssha/remote/hosts/web-1:",
	}
	last := -1
	for _, source := range ordered {
		index := strings.Index(text, source)
		if index <= last {
			t.Fatalf("source order missing or incorrect for %q:\n%s", source, text)
		}
		last = index
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("doctor executed alias source: %v", err)
	}
	if _, err := os.Stat(startupMarker); !os.IsNotExist(err) {
		t.Fatalf("syntax check executed BASH_ENV: %v", err)
	}
}

func TestDoctorRejectsInvalidAliasSyntaxWithoutExecution(t *testing.T) {
	fakeDoctorSSH(t)
	home := t.TempDir()
	marker := filepath.Join(home, "executed")
	put(t, aliasPath(home, "shared"), "touch "+shellQuote(marker)+"\nif then\n")
	var stderr bytes.Buffer
	err := (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
	if err == nil || ExitCode(err) != 1 || !strings.Contains(stderr.String(), "invalid Bash syntax") {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
	if strings.Contains(stderr.String(), "touch ") {
		t.Fatalf("diagnostic exposed source contents:\n%s", &stderr)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("syntax check executed alias source: %v", err)
	}
}

func TestAliasSymlinksAreFollowed(t *testing.T) {
	fakeDoctorSSH(t)
	home := t.TempDir()
	dotfiles := filepath.Join(home, "dotfiles")
	put(t, filepath.Join(dotfiles, "aliases"), "alias x='shared'\n")
	put(t, filepath.Join(dotfiles, "web-1"), "alias y='host'\n")
	link := func(target, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(dotfiles, "aliases"), ".config/ssha/shared")
	link(filepath.Join(dotfiles, "web-1"), ".config/ssha/remote/hosts/web-1")
	link(filepath.Join(dotfiles, "missing"), ".config/ssha/remote/hosts/dangling")

	config := aliasConfig(home)
	got, err := buildAliases(config, "web-1")
	want := "[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n\nalias x='shared'\n\nalias y='host'\n"
	if err != nil || string(got) != want {
		t.Fatalf("connection content %q, %v; want %q", got, err, want)
	}
	var text bytes.Buffer
	if err := listAliases(&text, config, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "=== Available host-specific files ===\n  web-1\n\n") {
		t.Fatalf("symlinked host file missing or dangling link listed:\n%s", &text)
	}
	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, ""); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.HostFiles, []string{"web-1"}) {
		t.Fatalf("host files %q", result.HostFiles)
	}

	var stderr bytes.Buffer
	err = (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
	if err != nil || strings.Count(stderr.String(), "readable via symlink; valid Bash syntax") != 2 {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
	stderr.Reset()
	err = (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "dangling"})
	if err != nil || !strings.Contains(stderr.String(), "WARN  ssha/remote/hosts/dangling: symlink target is missing") {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
	link(dotfiles, ".config/ssha/remote/hosts/directory")
	stderr.Reset()
	err = (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "directory"})
	if err == nil || ExitCode(err) != 1 || !strings.Contains(stderr.String(), "must be a regular file or a symlink to one") {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
}

func TestDoctorWarnsWhenBashIsUnavailable(t *testing.T) {
	home := t.TempDir()
	put(t, aliasPath(home, "shared"), "alias x='safe'\n")
	bin := t.TempDir()
	for _, name := range []string{"ssh"} {
		path := filepath.Join(bin, name)
		put(t, path, "#!/bin/sh\nexit 0\n")
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	var stderr bytes.Buffer
	err := (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
	if err != nil || ExitCode(err) != 0 || !strings.Contains(stderr.String(), "syntax checks are skipped") {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
}

func TestListAndOverrides(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "local"), "alias onlylocal='local'\nalias x='local'\n")
	put(t, aliasPath(home, "shared"), "alias x='shared'\n")
	put(t, aliasPath(home, "remote/common"), "  alias x='common'\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias x='host'\n")
	put(t, aliasPath(home, "remote/hosts/aaa"), "")
	if err := os.Mkdir(aliasPath(home, "remote/hosts/ignored-directory"), 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := listAliases(&out, config, "web-1"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Contains(text, "onlylocal") || strings.Contains(text, "Available host") {
		t.Fatalf("unexpected local content:\n%s", text)
	}
	for _, want := range []string{
		"alias x='host'", "remote load order",
		"ssha/shared -> ssha/remote/common -> ssha/remote/hosts/web-1",
		"=== ssha/remote/hosts/web-1 (" + aliasPath(home, "remote/hosts/web-1") + ") ===",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	out.Reset()
	if err := listAliases(&out, config, ""); err != nil {
		t.Fatal(err)
	}
	text = out.String()
	if !strings.Contains(text, "onlylocal") || !strings.Contains(text, "  aaa\n  web-1\n") ||
		strings.Contains(text, "ignored-directory") || strings.Contains(text, "alias x='host'") {
		t.Fatalf("wrong overview:\n%s", text)
	}
}

func TestInvalidHostFileNamesAreIgnored(t *testing.T) {
	fakeDoctorSSH(t)
	home := t.TempDir()
	config := aliasConfig(home)
	for _, name := range []string{"valid-host", "bad host", "-dash", "über", "evil\n  injected", ".x", "!web-*", "web-[ab]"} {
		put(t, aliasPath(home, "remote/hosts/"+name), "alias x='host'\n")
	}
	put(t, aliasPath(home, "remote/common"), "alias x='common'\n")

	valid, patterns, ignored, err := hostFiles(config)
	if err != nil || !slices.Equal(valid, []string{".x", "valid-host"}) ||
		len(patterns) != 0 ||
		!slices.Equal(ignored, []string{"!web-*", "-dash", "bad host", "evil\n  injected", "web-[ab]", "über"}) {
		t.Fatalf("hostFiles: %q, patterns %q, ignored %q, %v", valid, patterns, ignored, err)
	}
	for _, name := range ignored {
		if _, err := resolveTarget(name); err == nil {
			t.Fatalf("ignored host file %q is a valid target", name)
		}
	}

	var text bytes.Buffer
	if err := listAliases(&text, config, ""); err != nil {
		t.Fatal(err)
	}
	want := "=== Available host-specific files ===\n  .x\n  valid-host\n\n" +
		"=== Available host-specific patterns ===\n  (none)\n\n" +
		"=== Ignored host files (invalid target names, never loaded) ===\n" +
		"  \"!web-*\"\n  \"-dash\"\n  \"bad host\"\n  \"evil\\n  injected\"\n  \"web-[ab]\"\n  \"über\"\n" +
		"Use ASCII host names; patterns may also contain '*' and '?'.\n"
	if !strings.Contains(text.String(), want) || strings.Contains(text.String(), "\n  injected") {
		t.Fatalf("text listing:\n%s", &text)
	}
	text.Reset()
	if err := listAliases(&text, config, "valid-host"); err != nil || strings.Contains(text.String(), "=== Ignored host files") {
		t.Fatalf("host listing must not include the overview sections: %v\n%s", err, &text)
	}

	var encoded bytes.Buffer
	if err := listAliasesJSON(&encoded, config, ""); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(encoded.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || !slices.Equal(result.HostFiles, valid) ||
		!slices.Equal(result.PatternFiles, patterns) || !slices.Equal(result.IgnoredHostFiles, ignored) {
		t.Fatalf("JSON host files %q, patterns %q, ignored %q", result.HostFiles, result.PatternFiles, result.IgnoredHostFiles)
	}

	for _, args := range [][]string{{"doctor"}, {"doctor", "valid-host"}} {
		var stderr bytes.Buffer
		err := (App{Home: home, Err: &stderr}).Run(context.Background(), args)
		wantWarning := `WARN  host files: 6 never loaded because of invalid target names: "!web-*", "-dash", "bad host", "evil\n  injected", "web-[ab]", "über"`
		if err != nil || !strings.Contains(stderr.String(), wantWarning) ||
			!strings.Contains(stderr.String(), "Result: passed with 1 warning(s)") {
			t.Fatalf("%q: %v\n%s", args, err, &stderr)
		}
	}

	var stderr bytes.Buffer
	if err := (App{Home: t.TempDir(), Err: &stderr}).Run(context.Background(), []string{"doctor"}); err != nil ||
		strings.Contains(stderr.String(), "host files") {
		t.Fatalf("doctor reported host files without ignored names: %v\n%s", err, &stderr)
	}
}

func TestListAliasesJSON(t *testing.T) {
	home := t.TempDir()
	config := aliasConfig(home)
	put(t, aliasPath(home, "shared"), "alias shared='shared'\nalias overlap='shared'\n")
	put(t, aliasPath(home, "remote/common"), "alias overlap='common'\nalias common='common'\n")
	put(t, aliasPath(home, "remote/hosts/web-1"), "alias overlap='host'\n")
	put(t, aliasPath(home, "remote/hosts/aaa"), "")
	invalidName := string([]byte{0xff})
	if err := os.WriteFile(aliasPath(home, "remote/hosts/"+invalidName), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(aliasPath(home, "remote/hosts/ignored-directory"), 0700); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := listAliasesJSON(&out, config, ""); err != nil {
		t.Fatal(err)
	}
	var overview aliasListJSON
	if err := json.Unmarshal(out.Bytes(), &overview); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if overview.SchemaVersion != 1 || overview.Host != nil || len(overview.Sources) != 4 {
		t.Fatalf("unexpected overview envelope: %#v", overview)
	}
	if overview.Sources[0].Context != "local" || overview.Sources[0].LoadPosition != 1 ||
		overview.Sources[0].Path != "ssha/local" || overview.Sources[0].Exists {
		t.Fatalf("wrong local source metadata: %#v", overview.Sources[0])
	}
	if overview.Sources[2].Context != "remote" || overview.Sources[2].LoadPosition != 1 ||
		overview.Sources[3].Path != "ssha/remote/common" {
		t.Fatalf("wrong remote source ordering: %#v", overview.Sources[2:])
	}
	if !slices.Equal(overview.HostFiles, []string{"aaa", "web-1"}) ||
		!slices.Equal(overview.IgnoredHostFiles, []string{"\uFFFD"}) {
		t.Fatalf("wrong host-file lists: %#v, ignored %#v", overview.HostFiles, overview.IgnoredHostFiles)
	}
	for _, override := range overview.Overrides {
		if override.Context == "remote" && override.Name == "overlap" {
			if len(override.Definitions) != 2 || override.Winner.Path != "ssha/remote/common" {
				t.Fatalf("overview included host-specific aliases: %#v", override)
			}
		}
	}

	out.Reset()
	if err := listAliasesJSON(&out, config, "web-1"); err != nil {
		t.Fatal(err)
	}
	var hostResult aliasListJSON
	if err := json.Unmarshal(out.Bytes(), &hostResult); err != nil {
		t.Fatalf("invalid host JSON: %v\n%s", err, out.String())
	}
	if hostResult.Host == nil || *hostResult.Host != "web-1" || len(hostResult.Sources) != 3 ||
		len(hostResult.HostFiles) != 0 || hostResult.IgnoredHostFiles == nil || len(hostResult.IgnoredHostFiles) != 0 {
		t.Fatalf("unexpected host result: %#v", hostResult)
	}
	var foundWinner bool
	for _, override := range hostResult.Overrides {
		if override.Context == "remote" && override.Name == "overlap" {
			foundWinner = override.Winner.Path == "ssha/remote/hosts/web-1" && override.Winner.Line == 1 && len(override.Definitions) == 3
		}
	}
	if !foundWinner {
		t.Fatalf("host override or winner missing: %#v", hostResult.Overrides)
	}
	for _, alias := range hostResult.Aliases {
		if alias.Name == "overlap" {
			wantLine := 1
			if alias.Source.Path == "ssha/shared" {
				wantLine = 2
			}
			if alias.Source.Line != wantLine || alias.Context != "remote" {
				t.Fatalf("wrong alias source location: %#v", alias)
			}
		}
	}
}

func TestListAliasesJSONLocalContextMatchesShellHook(t *testing.T) {
	home := t.TempDir()
	put(t, aliasPath(home, "local"), "alias x='local'\n")
	put(t, aliasPath(home, "shared"), "alias x='shared'\n")
	put(t, aliasPath(home, "remote/common"), "alias x='common'\n")
	var out bytes.Buffer
	if err := listAliasesJSON(&out, aliasConfig(home), ""); err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	var local []string
	for _, source := range result.Sources {
		if source.Context == "local" {
			local = append(local, source.Path)
		}
	}
	if !slices.Equal(local, localSourceNames) {
		t.Fatalf("local sources %q, want %q", local, localSourceNames)
	}
	for _, alias := range result.Aliases {
		if alias.Context == "local" && alias.Source.Path == "ssha/remote/common" {
			t.Fatalf("remote-only alias listed locally: %#v", alias)
		}
	}
	want := aliasJSONLocation{Path: "ssha/shared", Line: 1}
	if len(result.Overrides) != 2 || result.Overrides[0].Context != "local" ||
		len(result.Overrides[0].Definitions) != 2 || result.Overrides[0].Winner != want {
		t.Fatalf("wrong local override: %#v", result.Overrides)
	}

	position := 0
	for _, name := range localSourceNames {
		index := strings.Index(shellHook[position:], `. "$_ssha_config_home/`+name+`"`)
		if index < 0 {
			t.Fatalf("shell hook does not load %s after previous sources:\n%s", name, shellHook)
		}
		position += index + 1
	}
}

func TestListAliasesJSONDoesNotWriteOnReadError(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(aliasPath(home, "shared"), 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := listAliasesJSON(&out, aliasConfig(home), ""); err == nil {
		t.Fatal("expected source read error")
	}
	if out.Len() != 0 {
		t.Fatalf("wrote partial JSON before error: %q", out.String())
	}
}

func TestCLIListJSON(t *testing.T) {
	home := t.TempDir()
	put(t, aliasPath(home, "shared"), "alias shared='shared'\n")
	var out, stderr bytes.Buffer
	err := (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), []string{"list", "--json", "root@web-1"})
	if err != nil {
		t.Fatal(err)
	}
	var result aliasListJSON
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, out.String())
	}
	if result.Host == nil || *result.Host != "web-1" || stderr.Len() != 0 {
		t.Fatalf("wrong CLI result: %#v; stderr %q", result, stderr.String())
	}

	out.Reset()
	err = (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), []string{"list", "--json", "../bad"})
	if err == nil || out.Len() != 0 {
		t.Fatalf("invalid host: got %v and output %q", err, out.String())
	}
}

func TestAliasConfigHomeSelection(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(t.TempDir(), "config with spaces")
	put(t, aliasPath(home, "shared"), "alias fromdefault='default'\n")
	put(t, filepath.Join(custom, "ssha/shared"), "alias fromcustom='custom'\n")
	for _, legacy := range []string{".aliases.local", ".aliases", ".aliases.remote/common", ".aliases.remote/web-1"} {
		put(t, filepath.Join(home, legacy), "alias legacy='legacy'\n")
	}
	working := t.TempDir()
	put(t, filepath.Join(working, "relative/ssha/shared"), "alias fromrelative='relative'\n")
	t.Chdir(working)
	legacyOnly := t.TempDir()
	put(t, filepath.Join(legacyOnly, ".aliases"), "alias legacy='legacy'\n")
	put(t, filepath.Join(legacyOnly, ".aliases.remote/web-1"), "alias legacy='legacy'\n")

	for _, tc := range []struct {
		name, home, configHome string
		want                   []string
	}{
		{"unset", home, "", []string{"fromdefault"}},
		{"relative is ignored", home, "relative", []string{"fromdefault"}},
		{"absolute with spaces", home, custom, []string{"fromcustom"}},
		{"absolute without ssha directory", home, filepath.Join(custom, "missing"), nil},
		{"only legacy files", legacyOnly, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := App{Home: tc.home, ConfigHome: tc.configHome}
			var out bytes.Buffer
			app.Out = &out
			if err := app.Run(context.Background(), []string{"list", "--json", "root@web-1"}); err != nil {
				t.Fatal(err)
			}
			var result aliasListJSON
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, alias := range result.Aliases {
				got = append(got, alias.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("aliases %q, want %q", got, tc.want)
			}
			configHome, err := app.configHome()
			if err != nil {
				t.Fatal(err)
			}
			data, err := buildAliases(configHome, "web-1")
			if err != nil || strings.Contains(string(data), "legacy") || strings.Contains(string(data), "relative") {
				t.Fatalf("connection content %q, %v", data, err)
			}
		})
	}
}

func TestInvalidAliasConfigBase(t *testing.T) {
	fakeDoctorSSH(t)
	file := filepath.Join(t.TempDir(), "file")
	put(t, file, "")
	sshaFile := t.TempDir()
	put(t, filepath.Join(sshaFile, "ssha"), "")
	bases := map[string]string{"config home is a file": file, "ssha is a file": sshaFile}
	if os.Geteuid() != 0 {
		unreadable := t.TempDir()
		put(t, filepath.Join(unreadable, "ssha/shared"), "alias x='private'\n")
		if err := os.Chmod(filepath.Join(unreadable, "ssha"), 0000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(unreadable, "ssha"), 0700) })
		bases["inaccessible ssha directory"] = unreadable
	}
	for name, base := range bases {
		t.Run(name, func(t *testing.T) {
			for _, args := range [][]string{{"list"}, {"list", "web-1"}, {"list", "--json"}, {"web-1"}} {
				var out bytes.Buffer
				err := (App{Home: t.TempDir(), ConfigHome: base, In: strings.NewReader(""), Out: &out, Err: &bytes.Buffer{}}).Run(context.Background(), args)
				if err == nil || out.Len() != 0 {
					t.Fatalf("%q: got %v, output %q", args, err, &out)
				}
			}
			var stderr bytes.Buffer
			err := (App{Home: t.TempDir(), ConfigHome: base, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
			if ExitCode(err) != 1 || !strings.Contains(stderr.String(), "FAIL  ssha/shared:") ||
				!strings.Contains(stderr.String(), "WARN  host files: could not list "+filepath.Join(base, "ssha/remote/hosts")) {
				t.Fatalf("doctor: %v\n%s", err, &stderr)
			}
		})
	}
}

func TestAliasDirectorySymlink(t *testing.T) {
	fakeDoctorSSH(t)
	home := t.TempDir()
	dotfiles := filepath.Join(t.TempDir(), "dotfiles")
	put(t, filepath.Join(dotfiles, "ssha/shared"), "alias x='shared'\n")
	put(t, filepath.Join(dotfiles, "ssha/remote/hosts/web-1"), "alias y='host'\n")
	if err := os.MkdirAll(aliasConfig(home), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dotfiles, "ssha"), aliasPath(home, "")); err != nil {
		t.Fatal(err)
	}
	got, err := buildAliases(aliasConfig(home), "web-1")
	want := "[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n\nalias x='shared'\n\nalias y='host'\n"
	if err != nil || string(got) != want {
		t.Fatalf("connection content %q, %v; want %q", got, err, want)
	}
	if valid, _, _, err := hostFiles(aliasConfig(home)); err != nil || !slices.Equal(valid, []string{"web-1"}) {
		t.Fatalf("host files %q, %v", valid, err)
	}
	var stderr bytes.Buffer
	err = (App{Home: home, Err: &stderr}).Run(context.Background(), []string{"doctor", "web-1"})
	if err != nil || strings.Count(stderr.String(), "readable; valid Bash syntax") != 2 {
		t.Fatalf("got %v, report:\n%s", err, &stderr)
	}
}

func TestCLI(t *testing.T) {
	home := t.TempDir()
	for _, args := range [][]string{
		{}, {"--help", "extra"}, {"--version", "extra"}, {"-v", "extra"},
		{"--check-updates", "extra"}, {"--update", "extra"}, {"list", "a", "b"},
		{"list", "--json", "host", "extra"}, {"completion"}, {"completion", "fish"}, {"completion", "bash", "extra"},
		{"doctor", "--connect"}, {"doctor", "../bad"}, {"doctor", "host", "other"}, {"doctor", "--bad"},
		{"list", "../bad"}, {"init"}, {"init", "fish"}, {"init", "bash", "extra"},
		{"--"}, {"host", "extra"}, {"--bad"}, {"--", "-bad"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var out, stderr bytes.Buffer
			err := (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), args)
			if err == nil || ExitCode(err) != 1 {
				t.Fatalf("args %q: got %v", args, err)
			}
		})
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "Reserved targets"},
		{[]string{"-h"}, "Usage:"},
		{[]string{"--version"}, "ssha test-version\n"},
		{[]string{"-v"}, "ssha test-version\n"},
		{[]string{"init", "bash"}, shellHook},
		{[]string{"init", "zsh"}, shellHook},
		{[]string{"list"}, "(not found)"},
		{[]string{"list", "user@host"}, "ssha/remote/hosts/host"},
		{[]string{"list", "--json"}, `"schema_version":1`},
		{[]string{"completion", "bash"}, "complete -F _ssha_complete ssha"},
		{[]string{"completion", "zsh"}, "#compdef ssha"},
	} {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			var out bytes.Buffer
			err := (App{Home: home, Out: &out, Version: "test-version"}).Run(context.Background(), tc.args)
			if err != nil || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("got %q, %v; want %q", out.String(), err, tc.want)
			}
			if (tc.args[0] == "--help" || tc.args[0] == "-h") && !strings.Contains(out.String(), "\n  ssha hosts [--plain|--json]\n") {
				t.Fatalf("help output has incorrect hosts indentation: %q", out.String())
			}
		})
	}
}
