package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsolatedInstallation(t *testing.T) {
	root := t.TempDir()
	checkout := filepath.Join(root, "checkout")
	if err := os.Mkdir(checkout, 0700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"cmd", "internal"} {
		if err := os.CopyFS(filepath.Join(checkout, dir), os.DirFS(filepath.Join("../..", dir))); err != nil {
			t.Fatal(err)
		}
	}
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "go.mod"), mod, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	cmd := exec.Command("go", "install", "./cmd/ssha")
	cmd.Dir = checkout
	cmd.Env = append(os.Environ(), "GOBIN="+bin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("isolated install: %v, %s", err, out)
	}
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("shell unavailable: %v", err)
			}
			cmd := exec.Command(path, "-f", "-c", "command -v ssha; ssha --version; ssha list")
			cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME=", "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.HasPrefix(string(out), filepath.Join(bin, "ssha")+"\nssha dev\n") ||
				!strings.Contains(string(out), "(not found)") {
				t.Fatalf("fresh shell after isolated install: %v, %s", err, out)
			}
		})
	}
}
