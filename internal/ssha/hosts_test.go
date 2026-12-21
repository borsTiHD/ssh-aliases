package ssha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestHosts(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, ".ssh/config"), "Include *.config\nHost duplicate\n")
	put(t, filepath.Join(home, ".ssh/hosts.config"), "Host zeta alpha duplicate\nHost * !no wildcard-?\n")
	put(t, aliasPath(home, "remote/hosts/alias-only"), "")
	put(t, aliasPath(home, "remote/hosts/web-*"), "")
	for _, test := range []struct{ format, want string }{
		{"", "HOST"},
		{"--plain", "alpha\nduplicate\nzeta\n"},
		{"--json", `"schema_version":1`},
	} {
		t.Run(test.format, func(t *testing.T) {
			args := []string{"hosts"}
			if test.format != "" {
				args = append(args, test.format)
			}
			var out, stderr bytes.Buffer
			err := (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), args)
			if err != nil || !strings.Contains(out.String(), test.want) || stderr.Len() != 0 {
				t.Fatalf("output = %q, stderr = %q, error = %v", out.String(), stderr.String(), err)
			}
			if test.format == "--plain" && out.String() != test.want {
				t.Fatalf("plain = %q; want %q", out.String(), test.want)
			}
			if test.format == "" {
				for _, source := range []string{".ssh/config:2", ".ssh/hosts.config:1"} {
					if !strings.Contains(out.String(), source) {
						t.Fatalf("missing source %q in %q", source, out.String())
					}
				}
			}
			if test.format == "--json" {
				var result struct {
					SchemaVersion int       `json:"schema_version"`
					Hosts         []sshHost `json:"hosts"`
				}
				if err := json.Unmarshal(out.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				want, err := sshConfigHosts(home)
				if err != nil || result.SchemaVersion != 1 || !reflect.DeepEqual(result.Hosts, want) {
					t.Fatalf("result = %#v; want %#v, %v", result, want, err)
				}
			}
		})
	}
}

func TestHostsEmptyAndErrors(t *testing.T) {
	for _, test := range []struct{ format, want string }{
		{"plain", ""}, {"json", "{\"schema_version\":1,\"hosts\":[]}\n"}, {"table", "HOST  SOURCE\n"},
	} {
		t.Run(test.format, func(t *testing.T) {
			home := t.TempDir()
			var out bytes.Buffer
			if err := listSSHHosts(&out, home, test.format); err != nil || out.String() != test.want {
				t.Fatalf("empty = %q, %v; want %q", out.String(), err, test.want)
			}
			put(t, filepath.Join(home, ".ssh/config"), "Host valid\nInclude config\n")
			out.Reset()
			if err := listSSHHosts(&out, home, test.format); err == nil || out.Len() != 0 {
				t.Fatalf("partial output = %q, error = %v", out.String(), err)
			}
		})
	}
	for _, args := range [][]string{{"hosts", "host"}, {"hosts", "--bad"}, {"hosts", "--plain", "--json"}, {"hosts", "--json", "extra"}} {
		var out bytes.Buffer
		if err := (App{Home: t.TempDir(), Out: &out}).Run(context.Background(), args); err == nil || out.Len() != 0 {
			t.Fatalf("args %v: output %q, error %v", args, out.String(), err)
		}
	}
}

func TestHostsDoesNotExecuteConfigOrSSH(t *testing.T) {
	root := stubEnvironment(t, "web-1")
	home := os.Getenv("HOME")
	marker := filepath.Join(home, "executed")
	put(t, filepath.Join(home, ".ssh/config"), "Match exec \"touch "+marker+"\"\nHost web-1\n")
	var out, stderr bytes.Buffer
	if err := (App{Home: home, Out: &out, Err: &stderr}).Run(context.Background(), []string{"hosts", "--plain"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{marker, filepath.Join(root, "calls")} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("config or SSH executed: %q, %v", path, err)
		}
	}
}

type hostsErrorWriter struct{ err error }

func (writer hostsErrorWriter) Write(data []byte) (int, error) { return 0, writer.err }

func TestHostsWriterError(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, ".ssh/config"), "Host example\n")
	want := errors.New("writer failed")
	for _, format := range []string{"table", "plain", "json"} {
		if err := listSSHHosts(hostsErrorWriter{want}, home, format); !errors.Is(err, want) {
			t.Fatalf("%s: %v", format, err)
		}
	}
}

func TestHostsEscapesSourceControls(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, ".ssh/config"), "Include *.config\n")
	put(t, filepath.Join(home, ".ssh/escape\x1b[31m.config"), "Host example\n")
	var out bytes.Buffer
	if err := listSSHHosts(&out, home, "table"); err != nil || strings.ContainsRune(out.String(), '\x1b') || !strings.Contains(out.String(), `\x1b`) {
		t.Fatalf("unsafe output = %q, %v", out.String(), err)
	}
}
