package ssha

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type doctorCheck struct {
	name   string
	level  string
	detail string
}

type doctorReport struct {
	checks   []doctorCheck
	warnings int
	failures int
}

func (r *doctorReport) add(level, name, detail string) {
	r.checks = append(r.checks, doctorCheck{name: name, level: level, detail: detail})
	if level == "WARN" {
		r.warnings++
	}
	if level == "FAIL" {
		r.failures++
	}
}

func (r doctorReport) write(out io.Writer) error {
	var text strings.Builder
	text.WriteString("ssha doctor:\n")
	for _, check := range r.checks {
		fmt.Fprintf(&text, "  %s  %s: %s\n", check.level, check.name, check.detail)
	}
	switch {
	case r.failures > 0:
		fmt.Fprintf(&text, "Result: %d error(s), %d warning(s)\n", r.failures, r.warnings)
	case r.warnings > 0:
		fmt.Fprintf(&text, "Result: passed with %d warning(s)\n", r.warnings)
	default:
		text.WriteString("Result: all checks passed\n")
	}
	_, err := io.WriteString(out, text.String())
	return err
}

type doctorFailure struct{}

func (doctorFailure) Error() string  { return "doctor found failed checks" }
func (doctorFailure) ExitCode() int  { return 1 }
func (doctorFailure) Reported() bool { return true }

func (a App) doctor(ctx context.Context, args []string) error {
	connect := false
	target := ""
	for _, arg := range args {
		switch {
		case arg == "--connect":
			if connect {
				return errors.New("usage: ssha doctor [--connect] [host]")
			}
			connect = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown doctor option %q", arg)
		case target == "":
			target = arg
		default:
			return errors.New("usage: ssha doctor [--connect] [host]")
		}
	}
	if connect && target == "" {
		return errors.New("usage: ssha doctor --connect <host>")
	}

	host := ""
	if target != "" {
		var err error
		host, err = resolveTarget(target)
		if err != nil {
			return err
		}
	}
	configHome, err := a.configHome()
	if err != nil {
		return err
	}

	var report doctorReport
	ssh, sshErr := exec.LookPath("ssh")
	if sshErr != nil {
		report.add("FAIL", "ssh", "not found in PATH")
	} else {
		report.add("OK", "ssh", "available in PATH")
	}
	_, patterns, ignored, hostFilesErr := hostFiles(configHome)
	if hostFilesErr != nil {
		report.add("WARN", "host files", "could not list "+hostFilesDir(configHome))
	} else if len(ignored) > 0 {
		quoted := make([]string, len(ignored))
		for i, name := range ignored {
			quoted[i] = strconv.Quote(name)
		}
		report.add("WARN", "host files", fmt.Sprintf("%d never loaded because of invalid target names: %s",
			len(ignored), strings.Join(quoted, ", ")))
	}

	if target != "" {
		bash, bashErr := exec.LookPath("bash")
		if bashErr != nil {
			report.add("WARN", "bash", "not found in PATH; syntax checks are skipped")
		}
		var sources []source
		if hostFilesErr != nil {
			sources = sourcePathsWithPatterns(configHome, host, false, nil)
		} else {
			sources = sourcePathsWithPatterns(configHome, host, false, matchingHostPatterns(patterns, host))
		}
		for _, source := range sources {
			check := inspectAliasSource(ctx, source, bash)
			report.add(check.level, check.name, check.detail)
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
		}
		if sshErr == nil {
			check := inspectMultiplexing(ctx, ssh, target)
			report.add(check.level, check.name, check.detail)
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
		}
	}

	if connect {
		if sshErr != nil {
			report.add("WARN", "connection probe", "skipped because ssh is unavailable")
		} else if err := runDoctorProbe(ctx, ssh, target); err != nil {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			report.add("FAIL", "connection probe", "SSH or remote Bash probe failed")
		} else {
			report.add("OK", "connection probe", "connection and remote Bash are available")
		}
	}

	if err := report.write(a.Err); err != nil {
		return fmt.Errorf("write doctor report: %w", err)
	}
	if report.failures > 0 {
		return doctorFailure{}
	}
	return nil
}

func inspectAliasSource(ctx context.Context, source source, bash string) doctorCheck {
	check := doctorCheck{name: source.name}
	info, err := os.Lstat(source.path)
	if errors.Is(err, os.ErrNotExist) {
		check.level, check.detail = "OK", "not found (optional)"
		return check
	}
	if err != nil {
		check.level, check.detail = "FAIL", "could not inspect source"
		return check
	}
	via := ""
	if info.Mode()&os.ModeSymlink != 0 {
		via = " via symlink"
		info, err = os.Stat(source.path)
		if errors.Is(err, os.ErrNotExist) {
			check.level, check.detail = "WARN", "symlink target is missing; treated as not found"
			return check
		}
		if err != nil {
			check.level, check.detail = "FAIL", "could not inspect symlink target"
			return check
		}
	}
	if !info.Mode().IsRegular() {
		check.level, check.detail = "FAIL", "must be a regular file or a symlink to one"
		return check
	}

	// O_NONBLOCK keeps a source swapped for a FIFO from blocking; Fstat below rejects it.
	fd, err := syscall.Open(source.path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		check.level, check.detail = "FAIL", "not readable"
		return check
	}
	file := os.NewFile(uintptr(fd), source.path)
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		check.level, check.detail = "FAIL", "source changed during inspection"
		return check
	}
	if bash == "" {
		check.level, check.detail = "WARN", "readable"+via+"; syntax check skipped"
		return check
	}
	cmd := exec.CommandContext(ctx, bash, "-n")
	cmd.Stdin = file
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "BASH_ENV=") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	if err := cmd.Run(); err != nil {
		check.level, check.detail = "FAIL", "invalid Bash syntax"
		return check
	}
	check.level, check.detail = "OK", "readable"+via+"; valid Bash syntax"
	return check
}

// inspectMultiplexing evaluates the local SSH configuration with "ssh -G",
// which does not connect, and reports whether the upload and session
// connections of ssha can share one authenticated connection.
func inspectMultiplexing(ctx context.Context, ssh, target string) doctorCheck {
	check := doctorCheck{name: "ssh multiplexing"}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ssh, "-G", target)
	cmd.Stderr = io.Discard
	output, err := cmd.Output()
	if err != nil {
		check.level, check.detail = "FAIL", "could not evaluate the SSH configuration (ssh -G failed)"
		return check
	}
	settings := make(map[string]string)
	for _, line := range strings.Split(string(output), "\n") {
		if key, value, ok := strings.Cut(line, " "); ok && strings.HasPrefix(key, "control") {
			settings[key] = value
		}
	}
	master, persist := settings["controlmaster"], settings["controlpersist"]
	switch {
	case settings["controlpath"] == "" || master == "false" || master == "":
		check.level, check.detail = "INFO", "not enabled; upload and session authenticate separately"
	case master != "auto" && master != "autoask":
		if master == "true" {
			master = "yes"
		}
		check.level, check.detail = "INFO", "ControlMaster "+master+" does not reuse connections; use auto"
	case persist == "" || persist == "no":
		check.level, check.detail = "INFO", "ControlPersist is off; the upload connection closes before the session starts"
	default:
		if persist != "yes" {
			persist += "s"
		}
		check.level, check.detail = "OK", "upload and session share one connection (ControlPersist "+persist+")"
	}
	return check
}

func runDoctorProbe(ctx context.Context, ssh, target string) error {
	cmd := exec.CommandContext(ctx, ssh, "-T", "-o", "LogLevel=ERROR", target,
		"bash --noprofile --norc -c true")
	cmd.Stdin = strings.NewReader("")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return cmd.Run()
}
