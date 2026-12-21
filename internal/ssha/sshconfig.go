package ssha

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	sshConfigMaxDepth = 32
	sshConfigMaxFiles = 1024
	sshConfigMaxBytes = 16 << 20
	sshConfigMaxLine  = 1 << 20
)

type sshHostSource struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type sshHost struct {
	Name    string          `json:"name"`
	Sources []sshHostSource `json:"sources"`
}

type sshConfigReader struct {
	home   string
	active map[string]bool
	hosts  map[string][]sshHostSource
	files  int
	bytes  int64
}

func sshConfigHosts(home string) ([]sshHost, error) {
	home, err := filepath.Abs(home)
	if err != nil {
		return nil, fmt.Errorf("resolve SSH config home: %w", err)
	}
	reader := sshConfigReader{home: home, active: make(map[string]bool), hosts: make(map[string][]sshHostSource)}
	if err := reader.read(filepath.Join(home, ".ssh", "config"), 0); err != nil {
		return nil, err
	}
	hosts := make([]sshHost, 0, len(reader.hosts))
	for name, sources := range reader.hosts {
		slices.SortFunc(sources, func(left, right sshHostSource) int {
			if order := strings.Compare(left.Path, right.Path); order != 0 {
				return order
			}
			return left.Line - right.Line
		})
		hosts = append(hosts, sshHost{Name: name, Sources: sources})
	}
	slices.SortFunc(hosts, func(left, right sshHost) int { return strings.Compare(left.Name, right.Name) })
	return hosts, nil
}

func (reader *sshConfigReader) read(path string, depth int) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect SSH config %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("SSH config %q is not a regular file", path)
	}
	if depth > sshConfigMaxDepth || reader.files >= sshConfigMaxFiles {
		return fmt.Errorf("SSH config %q: Include depth or file limit exceeded", path)
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve SSH config %q: %w", path, err)
	}
	if reader.active[canonical] {
		return fmt.Errorf("SSH config %q: Include cycle", path)
	}
	reader.active[canonical] = true
	defer delete(reader.active, canonical)
	reader.files++
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("read SSH config %q: %w", path, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, sshConfigMaxBytes-reader.bytes+1))
	if err != nil {
		return fmt.Errorf("read SSH config %q: %w", path, err)
	}
	reader.bytes += int64(len(data))
	if reader.bytes > sshConfigMaxBytes {
		return fmt.Errorf("SSH config %q: total byte limit exceeded", path)
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), sshConfigMaxLine+1)
	line := 0
	for scanner.Scan() {
		line++
		if len(scanner.Bytes()) > sshConfigMaxLine {
			return fmt.Errorf("SSH config %q:%d: line limit exceeded", path, line)
		}
		text := strings.TrimLeft(scanner.Text(), " \t\r")
		end := strings.IndexAny(text, " \t=")
		if end < 0 {
			end = len(text)
		}
		keyword := strings.ToLower(text[:end])
		if keyword != "host" && keyword != "include" {
			continue
		}
		arguments := strings.TrimLeft(text[end:], " \t")
		arguments = strings.TrimPrefix(arguments, "=")
		values, err := sshConfigWords(arguments)
		if err != nil {
			return fmt.Errorf("SSH config %q:%d: %w", path, line, err)
		}
		if len(values) == 0 {
			return fmt.Errorf("SSH config %q:%d: %s requires an argument", path, line, keyword)
		}
		for _, value := range values {
			if keyword == "include" {
				if err := reader.include(value, depth+1); err != nil {
					return fmt.Errorf("SSH config %q:%d: %w", path, line, err)
				}
				continue
			}
			if !validTargetPart(value, false) {
				continue
			}
			sourcePath := path
			if relative, err := filepath.Rel(reader.home, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				sourcePath = relative
			}
			source := sshHostSource{Path: filepath.ToSlash(sourcePath), Line: line}
			if !slices.Contains(reader.hosts[value], source) {
				reader.hosts[value] = append(reader.hosts[value], source)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read SSH config %q:%d: %w", path, line+1, err)
	}
	return nil
}

func (reader *sshConfigReader) include(pattern string, depth int) error {
	if strings.Contains(pattern, "${") || strings.Contains(pattern, "%") || (strings.HasPrefix(pattern, "~") && !strings.HasPrefix(pattern, "~/")) {
		return fmt.Errorf("unsupported Include path expansion in %q", pattern)
	}
	if strings.HasPrefix(pattern, "~/") {
		pattern = filepath.Join(reader.home, pattern[2:])
	} else if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(reader.home, ".ssh", pattern)
	}
	pattern = filepath.Clean(pattern)
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("invalid Include pattern %q: %w", pattern, err)
	}
	patternParts := strings.Split(pattern, string(filepath.Separator))
	for _, path := range paths {
		pathParts := strings.Split(path, string(filepath.Separator))
		hidden := false
		for position, part := range pathParts {
			if strings.HasPrefix(part, ".") && !strings.HasPrefix(patternParts[position], ".") && !strings.HasPrefix(patternParts[position], `\.`) {
				hidden = true
				break
			}
		}
		if hidden {
			continue
		}
		if err := reader.read(path, depth); err != nil {
			return err
		}
	}
	return nil
}

func sshConfigWords(text string) ([]string, error) {
	var words []string
	for {
		text = strings.TrimLeft(text, " \t\r")
		if text == "" || text[0] == '#' {
			return words, nil
		}
		var word strings.Builder
		var quote byte
		position := 0
		for position < len(text) {
			character := text[position]
			if quote == 0 && strings.ContainsRune(" \t\r", rune(character)) {
				break
			}
			if character == '\\' && position+1 < len(text) {
				next := text[position+1]
				if next == '\\' || next == '"' || next == '\'' || quote == 0 && (next == ' ' || next == '\t') {
					word.WriteByte(next)
					position += 2
					continue
				}
			}
			if character == '"' || character == '\'' {
				if quote == 0 {
					quote = character
				} else if quote == character {
					quote = 0
				} else {
					word.WriteByte(character)
				}
			} else {
				word.WriteByte(character)
			}
			position++
		}
		if quote != 0 {
			return nil, errors.New("unterminated quote")
		}
		words = append(words, word.String())
		text = text[position:]
	}
}
