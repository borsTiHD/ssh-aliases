package ssha

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionScripts(t *testing.T) {
	home := t.TempDir()
	remoteDir := aliasPath(home, "remote/hosts")
	if err := os.MkdirAll(remoteDir, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, aliasPath(home, "remote/common"), "")
	marker := filepath.Join(home, "executed")
	for _, name := range []string{"web-1", "common", "-bad", "bad;touch", "web two", ".hidden", "web-*", "web-?"} {
		contents := []byte(nil)
		if name == "web-1" {
			contents = []byte("touch " + shellQuote(marker) + "\n")
		}
		if err := os.WriteFile(filepath.Join(remoteDir, name), contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(remoteDir, "web-directory"), 0700); err != nil {
		t.Fatal(err)
	}
	fakeBin := t.TempDir()
	completionExecutable(t, fakeBin)
	put(t, filepath.Join(home, ".ssh/config"), "Host config-only web-1\nMatch exec \"touch "+marker+"\"\n")
	for _, name := range []string{"ssh"} {
		path := filepath.Join(fakeBin, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n: > "+shellQuote(marker)+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}

	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			var output bytes.Buffer
			if err := (App{Out: &output}).Run(context.Background(), []string{"completion", shell}); err != nil {
				t.Fatal(err)
			}
			if output.String() != completionScript(shell) {
				t.Fatalf("unexpected %s completion output", shell)
			}
			if strings.Contains(output.String(), "source ") || strings.Contains(output.String(), "ssh ") {
				t.Fatalf("completion script may execute a file or connection command:\n%s", output.String())
			}

			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is unavailable", shell)
			}
			scriptPath := filepath.Join(t.TempDir(), "ssha-completion")
			if err := os.WriteFile(scriptPath, output.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if result, err := exec.Command(shellPath, "-n", scriptPath).CombinedOutput(); err != nil {
				t.Fatalf("invalid %s completion syntax: %v\n%s", shell, err, result)
			}

			var command *exec.Cmd
			if shell == "bash" {
				command = exec.Command(shellPath, "-c", `source "$1"; COMPREPLY=(); _ssha_add_hosts "$2"; printf '%s\n' "${COMPREPLY[@]}"`, shell, scriptPath, "")
			} else {
				command = exec.Command(shellPath, "-f", "-c", `compdef() { :; }
compadd() {
  local arg take=0
  for arg in "$@"; do
    if (( take )); then
      [[ "$arg" == "$PREFIX"* ]] && reply+=("$arg")
      take=0
    elif [[ "$arg" == -- ]]; then
      take=1
    fi
  done
}
source "$1"
PREFIX="$2"
reply=()
_ssha_add_hosts
print -l -- "${reply[@]}"`, shell, scriptPath, "")
			}
			command.Env = []string{"HOME=" + home, "PATH=" + fakeBin + ":" + os.Getenv("PATH")}
			result, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("run %s host completion: %v\n%s", shell, err, result)
			}
			if string(result) != ".hidden\ncommon\nconfig-only\nweb-1\n" {
				t.Fatalf("unsafe or missing %s candidates: %q", shell, result)
			}
			if valid, _, _, err := hostFiles(aliasConfig(home)); err != nil || strings.Join(valid, "\n") != ".hidden\ncommon\nweb-1" {
				t.Fatalf("unexpected alias-file candidates: %q, %v", valid, err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("completion executed alias content or a connection command: %v", err)
			}
		})
	}
}

// completionCases list a command line ending at the cursor and the expected
// candidates. Bash keeps a breaking @ in the replaced text, so its candidates
// for user@host start with "@" when COMP_WORDBREAKS contains @.
var completionCases = []struct {
	line                 string
	want, bashBreakingAt string
}{
	{"ssha we", "web-1\n", ""},
	{"ssha conf", "config-only\n", ""},
	{"ssha root@conf", "root@config-only\n", "@config-only\n"},
	{"ssha list conf", "config-only\n", ""},
	{"ssha doctor conf", "config-only\n", ""},
	{"ssha -- conf", "config-only\n", ""},
	{"ssha hos", "hosts\n", ""},
	{"ssha hosts --p", "--plain\n", ""},
	{"ssha hosts --j", "--json\n", ""},
	{"ssha hosts conf", "", ""},
	{"ssha hosts --json --p", "", ""},
	{"ssha list we", "web-1\n", ""},
	{"ssha list --json we", "web-1\n", ""},
	{"ssha list --j", "--json\n", ""},
	{"ssha list web-1 we", "", ""},
	{"ssha doctor we", "web-1\n", ""},
	{"ssha doctor --connect we", "web-1\n", ""},
	{"ssha -- we", "web-1\n", ""},
	{"ssha completion z", "zsh\n", ""},
	{"ssha root@we", "root@web-1\n", "@web-1\n"},
	{"ssha user+x@", "user+x@config-only\nuser+x@web-1\n", "@config-only\n@web-1\n"},
	{"ssha list root@we", "root@web-1\n", "@web-1\n"},
	{"ssha list --json root@we", "root@web-1\n", "@web-1\n"},
	{"ssha doctor --connect root@we", "root@web-1\n", "@web-1\n"},
	{"ssha -- root@we", "root@web-1\n", "@web-1\n"},
	{"ssha init root@z", "", ""},
	{"ssha -bad@we", "", ""},
	{"ssha a@b@we", "", ""},
	{"ssha root@web-1 ", "", ""},
	{"ssha list root@web-1 we", "", ""},
}

func completionHome(t *testing.T) (home, scripts string) {
	t.Helper()
	home = t.TempDir()
	put(t, aliasPath(home, "remote/hosts/web-1"), "")
	put(t, filepath.Join(home, ".ssh/config"), "Host config-only web-1\n")
	scripts = t.TempDir()
	completionExecutable(t, scripts)
	for _, shell := range []string{"bash", "zsh"} {
		if err := os.WriteFile(filepath.Join(scripts, shell), []byte(completionScript(shell)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return home, scripts
}

func TestBashCompletionPositions(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is unavailable")
	}
	home, scripts := completionHome(t)
	for _, wordbreaks := range []string{" \t\n\"'@><=;|&(:", " \t\n\"'><=;|&(:"} {
		breakingAt := strings.Contains(wordbreaks, "@")
		for _, tc := range completionCases {
			want := tc.want
			if breakingAt && tc.bashBreakingAt != "" {
				want = tc.bashBreakingAt
			}
			t.Run(fmt.Sprintf("%s/at=%v", tc.line, breakingAt), func(t *testing.T) {
				command := exec.Command(bash, "-c", `source "$1"; COMP_WORDBREAKS="$3"; COMP_LINE="$2"; COMP_POINT=${#COMP_LINE}; _ssha_complete; (( ${#COMPREPLY[@]} )) && printf '%s\n' "${COMPREPLY[@]}"; true`,
					"bash", filepath.Join(scripts, "bash"), tc.line, wordbreaks)
				command.Env = []string{"HOME=" + home, "PATH=" + scripts + ":" + os.Getenv("PATH")}
				result, err := command.CombinedOutput()
				if err != nil || string(result) != want {
					t.Fatalf("got %q, %v; want %q", result, err, want)
				}
			})
		}
	}
}

func TestZshCompletionPositions(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is unavailable")
	}
	home, scripts := completionHome(t)
	// compadd and compset only work inside completion widgets; these stubs model
	// the matching against PREFIX and the IPREFIX handling of compset -P '*@'.
	const harness = `compdef() { :; }
compadd() {
  local arg take=0
  for arg in "$@"; do
    if (( take )); then
      [[ "$arg" == "$PREFIX"* ]] && reply+=("$IPREFIX$arg")
    elif [[ "$arg" == -- ]]; then
      take=1
    fi
  done
}
compset() {
  [[ "$1" == -P && "$2" == '*@' && "$PREFIX" == *@* ]] || return 1
  IPREFIX+="${PREFIX%@*}@"
  PREFIX="${PREFIX##*@}"
}
source "$1"
words=(${(z)2})
[[ "$2" == *' ' ]] && words+=('')
CURRENT=${#words}
PREFIX="$words[CURRENT]"
IPREFIX=''
reply=()
_ssha
(( ${#reply} )) && print -l -- "${reply[@]}"
true`
	for _, tc := range completionCases {
		t.Run(tc.line, func(t *testing.T) {
			command := exec.Command(zsh, "-f", "-c", harness, "zsh", filepath.Join(scripts, "zsh"), tc.line)
			command.Env = []string{"HOME=" + home, "PATH=" + scripts + ":" + os.Getenv("PATH")}
			result, err := command.CombinedOutput()
			if err != nil || string(result) != tc.want {
				t.Fatalf("got %q, %v; want %q", result, err, tc.want)
			}
		})
	}
}

func TestCompletionUsesXDGConfigHome(t *testing.T) {
	home, scripts := completionHome(t)
	dotfiles := filepath.Join(t.TempDir(), "dotfiles")
	put(t, filepath.Join(dotfiles, "ssha/remote/hosts/custom-host"), "")
	custom := filepath.Join(t.TempDir(), "config with ' spaces")
	if err := os.MkdirAll(custom, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dotfiles, "ssha"), filepath.Join(custom, "ssha")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(home, ".aliases.remote/legacy-host"), "")
	put(t, aliasPath(home, "remote/hosts/default-host"), "")
	working := t.TempDir()
	put(t, filepath.Join(working, "relative/ssha/remote/hosts/relative-host"), "")
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is unavailable", shell)
			}
			script := `source "$1"; COMPREPLY=(); _ssha_add_hosts ""; printf '%s\n' "${COMPREPLY[@]}"`
			arguments := []string{"-c", script, shell, filepath.Join(scripts, shell)}
			if shell == "zsh" {
				script = `compdef() { :; }
compadd() { shift 2; printf '%s\n' "$@"; }
source "$1"
_ssha_add_hosts`
				arguments = []string{"-f", "-c", script, shell, filepath.Join(scripts, shell)}
			}
			for _, tc := range []struct{ name, value, want string }{
				{"empty", "", "config-only\ndefault-host\nweb-1\n"},
				{"relative", "relative", "config-only\ndefault-host\nweb-1\n"},
				{"absolute via symlinked directory", custom, "config-only\ncustom-host\nweb-1\n"},
				{"absolute missing", filepath.Join(custom, "missing"), "config-only\nweb-1\n"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					command := exec.Command(shellPath, arguments...)
					command.Dir = working
					command.Env = []string{"HOME=" + home, "PATH=" + scripts + ":" + os.Getenv("PATH"), "XDG_CONFIG_HOME=" + tc.value}
					result, err := command.CombinedOutput()
					if err != nil || string(result) != tc.want {
						t.Fatalf("got %q, %v; want %q", result, err, tc.want)
					}
				})
			}
		})
	}
}

func completionExecutable(t *testing.T, directory string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nGORACE=atexit_sleep_ms=0 SSHA_COMPLETION_HELPER=1 exec " + shellQuote(executable) + " -test.run=^TestCompletionHostsProcess$ -- \"$@\"\n"
	path := filepath.Join(directory, "ssha")
	put(t, path, script)
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
}

func TestCompletionHostsProcess(t *testing.T) {
	if os.Getenv("SSHA_COMPLETION_HELPER") != "1" {
		return
	}
	args := os.Args[len(os.Args)-2:]
	if args[0] != "hosts" || args[1] != "--plain" {
		os.Exit(2)
	}
	if err := (App{Out: os.Stdout, Err: os.Stderr}).Run(context.Background(), args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCompletionDynamicHosts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is unavailable", shell)
			}
			home, scripts := completionHome(t)
			if shell == "bash" {
				sortPath, err := exec.LookPath("sort")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(sortPath, filepath.Join(scripts, "sort")); err != nil {
					t.Fatal(err)
				}
			}
			setup := `compdef() { :; }
compadd() { shift 2; printf '%s\n' "$@"; }
source "$1/$2"
collect() { _ssha_add_hosts; }
`
			if shell == "bash" {
				setup = `source "$1/$2"
collect() { COMPREPLY=(); _ssha_add_hosts ""; ((${#COMPREPLY[@]})) && printf '%s\n' "${COMPREPLY[@]}"; }
`
			}
			script := setup + `collect
printf 'Host after web-1\n' > "$HOME/.ssh/config"
collect
printf 'Host partial\nInclude config\n' > "$HOME/.ssh/config"
collect
mv "$1/ssha" "$1/unavailable"
PATH="$1"
collect
`
			arguments := []string{"-c", script, shell, scripts, shell}
			if shell == "zsh" {
				arguments = append([]string{"-f"}, arguments...)
			}
			command := exec.Command(shellPath, arguments...)
			command.Env = []string{"HOME=" + home, "PATH=" + scripts + ":" + os.Getenv("PATH")}
			out, err := command.CombinedOutput()
			want := "config-only\nweb-1\nafter\nweb-1\nweb-1\nweb-1\n"
			if err != nil || string(out) != want {
				t.Fatalf("dynamic completion = %q, %v; want %q", out, err, want)
			}
		})
	}
}

func TestCompletionRejectsInvalidCandidates(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is unavailable", shell)
			}
			home, scripts := completionHome(t)
			put(t, filepath.Join(scripts, "ssha"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$HOME/calls\"\nprintf '%s\\n' web-1 valid -bad . .. 'bad name' 'bad;command'\n")
			setup := `compdef() { :; }; compadd() { shift 2; printf '%s\n' "$@"; }; source "$1/zsh"; _ssha_add_hosts`
			if shell == "bash" {
				setup = `source "$1/bash"; COMPREPLY=(); _ssha_add_hosts ""; printf '%s\n' "${COMPREPLY[@]}"`
			}
			arguments := []string{"-c", setup, shell, scripts}
			if shell == "zsh" {
				arguments = append([]string{"-f"}, arguments...)
			}
			command := exec.Command(shellPath, arguments...)
			command.Env = []string{"HOME=" + home, "PATH=" + scripts + ":" + os.Getenv("PATH")}
			out, err := command.CombinedOutput()
			if err != nil || string(out) != "valid\nweb-1\n" {
				t.Fatalf("filtered completion = %q, %v", out, err)
			}
			if calls := read(t, filepath.Join(home, "calls")); calls != "hosts --plain\n" {
				t.Fatalf("unexpected calls: %q", calls)
			}
		})
	}
}
