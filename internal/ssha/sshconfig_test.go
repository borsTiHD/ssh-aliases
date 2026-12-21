package ssha

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSSHConfigHosts(t *testing.T) {
	t.Run("includes and literal hosts", func(t *testing.T) {
		home := t.TempDir()
		put(t, filepath.Join(home, ".ssh/config"), "Include ~/.ssh/*.config\nInclude missing *.absent\nHost root\n")
		put(t, filepath.Join(home, ".ssh/a.config"), " Host=web-2 web-1 web-? !excluded * bad/name\nInclude nested/child\n")
		put(t, filepath.Join(home, ".ssh/b.config"), "hOsT \"git.example\" 'git' # comment\nHost web-1\nMatch exec \"touch marker\"\nInclude nested/child\n")
		put(t, filepath.Join(home, ".ssh/nested/child"), "Include \"with space\"\nHost nested\n")
		put(t, filepath.Join(home, ".ssh/with space"), "Host spaced\nHostName ignored\n")
		put(t, filepath.Join(home, ".ssh/not-included"), "Host invisible\n")
		put(t, filepath.Join(home, ".ssh/.hidden.config"), "Host hidden\n")
		hosts, err := sshConfigHosts(home)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, host := range hosts {
			names = append(names, host.Name)
		}
		if want := []string{"git", "git.example", "nested", "root", "spaced", "web-1", "web-2"}; !reflect.DeepEqual(names, want) {
			t.Fatalf("hosts = %v; want %v", names, want)
		}
		if want := []sshHostSource{{".ssh/a.config", 1}, {".ssh/b.config", 2}}; !reflect.DeepEqual(hosts[5].Sources, want) {
			t.Fatalf("sources = %#v; want %#v", hosts[5].Sources, want)
		}
		if len(hosts[2].Sources) != 1 {
			t.Fatalf("repeated includes duplicated sources: %#v", hosts[2])
		}
	})
	t.Run("missing config", func(t *testing.T) {
		hosts, err := sshConfigHosts(t.TempDir())
		if err != nil || hosts == nil || len(hosts) != 0 {
			t.Fatalf("hosts = %#v, %v", hosts, err)
		}
	})
	for _, test := range []struct{ name, config, want string }{
		{"cycle", "Include config\n", "Include cycle"},
		{"quote", "Host \"unfinished\n", "unterminated quote"},
		{"empty", "Include # comment\n", "requires an argument"},
		{"environment", "Include ${HOME}/config\n", "unsupported Include"},
		{"token", "Include %h.config\n", "unsupported Include"},
		{"other home", "Include ~other/config\n", "unsupported Include"},
		{"glob", "Include [\n", "invalid Include pattern"},
		{"directory", "Include .\n", "not a regular file"},
		{"line limit", "Host " + strings.Repeat("a", sshConfigMaxLine), "token too long"},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			put(t, filepath.Join(home, ".ssh/config"), test.config)
			if _, err := sshConfigHosts(home); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v; want %q", err, test.want)
			}
		})
	}
	t.Run("symlinks", func(t *testing.T) {
		home := t.TempDir()
		external := filepath.Join(t.TempDir(), "hosts")
		put(t, external, "Host external\n")
		put(t, filepath.Join(home, ".ssh/config"), "Include linked\n")
		if err := os.Symlink(external, filepath.Join(home, ".ssh/linked")); err != nil {
			t.Fatal(err)
		}
		hosts, err := sshConfigHosts(home)
		if err != nil || len(hosts) != 1 || hosts[0].Sources[0].Path != ".ssh/linked" {
			t.Fatalf("hosts = %#v, %v", hosts, err)
		}
		put(t, external, "Include config\n")
		if _, err := sshConfigHosts(home); err == nil || !strings.Contains(err.Error(), "Include cycle") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("explicit hidden file", func(t *testing.T) {
		home := t.TempDir()
		put(t, filepath.Join(home, ".ssh/config"), "Include .hidden.config\n")
		put(t, filepath.Join(home, ".ssh/.hidden.config"), "Host hidden\n")
		hosts, err := sshConfigHosts(home)
		if err != nil || len(hosts) != 1 || hosts[0].Name != "hidden" {
			t.Fatalf("hosts = %#v, %v", hosts, err)
		}
	})
	t.Run("unreadable file", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read files regardless of permission bits")
		}
		home := t.TempDir()
		path := filepath.Join(home, ".ssh/config")
		put(t, path, "Host hidden\n")
		if err := os.Chmod(path, 0000); err != nil {
			t.Fatal(err)
		}
		if _, err := sshConfigHosts(home); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestSSHConfigWords(t *testing.T) {
	for _, test := range []struct {
		text string
		want []string
	}{
		{" a b # ignored", []string{"a", "b"}},
		{`"a b" 'c d' escaped\ space`, []string{"a b", "c d", "escaped space"}},
		{`"hash#name" hash#name "escaped\"quote"`, []string{"hash#name", "hash#name", `escaped"quote`}},
		{" # empty", nil},
	} {
		got, err := sshConfigWords(test.text)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("words(%q) = %#v, %v; want %#v", test.text, got, err, test.want)
		}
	}
}

func TestSSHConfigLimits(t *testing.T) {
	for _, test := range []struct {
		name   string
		config string
		want   string
	}{
		{"files", strings.Repeat("Include child\n", sshConfigMaxFiles), "file limit"},
		{"bytes", strings.Repeat("Include child\n", 17), "byte limit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			put(t, filepath.Join(home, ".ssh/config"), test.config)
			child := "Host child\n"
			if test.name == "bytes" {
				child = strings.Repeat("#"+strings.Repeat("x", 1022)+"\n", 1024)
			}
			put(t, filepath.Join(home, ".ssh/child"), child)
			if _, err := sshConfigHosts(home); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v; want %q", err, test.want)
			}
		})
	}
	t.Run("depth", func(t *testing.T) {
		home := t.TempDir()
		put(t, filepath.Join(home, ".ssh/config"), "Include level-0\n")
		for level := 0; level <= sshConfigMaxDepth; level++ {
			put(t, filepath.Join(home, ".ssh", fmt.Sprintf("level-%d", level)), fmt.Sprintf("Include level-%d\n", level+1))
		}
		if _, err := sshConfigHosts(home); err == nil || !strings.Contains(err.Error(), "depth") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("absolute path", func(t *testing.T) {
		home := t.TempDir()
		path := filepath.Join(t.TempDir(), "external")
		put(t, path, "Host external\n")
		put(t, filepath.Join(home, ".ssh/config"), "Include "+filepath.Dir(path)+"//./external\n")
		hosts, err := sshConfigHosts(home)
		if err != nil || len(hosts) != 1 || hosts[0].Sources[0].Path != filepath.ToSlash(path) {
			t.Fatalf("hosts = %#v, %v", hosts, err)
		}
	})
}
