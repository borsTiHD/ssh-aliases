package ssha

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type source struct {
	name  string // slash-separated, relative to the XDG config directory
	path  string
	data  []byte
	found bool
}

// localSourceNames lists the files the "ssha init" shell hook loads, in order.
var localSourceNames = []string{"ssha/local", "ssha/shared"}

func sources(configHome, host string, local bool) ([]source, error) {
	paths, err := sourcePaths(configHome, host, local)
	if err != nil {
		return nil, err
	}
	return readSources(paths)
}

func readSources(result []source) ([]source, error) {
	for i := range result {
		data, err := os.ReadFile(result[i].path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", result[i].path, err)
		}
		result[i].data, result[i].found = data, err == nil
	}
	return result, nil
}

func sourcePaths(configHome, host string, local bool) ([]source, error) {
	var patterns []string
	if host != "" {
		_, foundPatterns, _, err := hostFiles(configHome)
		if err != nil {
			return nil, err
		}
		patterns = matchingHostPatterns(foundPatterns, host)
	}
	return sourcePathsWithPatterns(configHome, host, local, patterns), nil
}

func sourcePathsWithPatterns(configHome, host string, local bool, patterns []string) []source {
	names := []string{"ssha/shared", "ssha/remote/common"}
	if local {
		names = append([]string{"ssha/local"}, names...)
	}
	if host != "" {
		for _, pattern := range patterns {
			names = append(names, "ssha/remote/hosts/"+pattern)
		}
		names = append(names, "ssha/remote/hosts/"+host)
	}
	return namedSources(configHome, names)
}

func namedSources(configHome string, names []string) []source {
	result := make([]source, 0, len(names))
	for _, name := range names {
		result = append(result, source{
			name: name,
			path: filepath.Join(configHome, filepath.FromSlash(name)),
		})
	}
	return result
}

func hostFilesDir(configHome string) string {
	return filepath.Join(configHome, "ssha", "remote", "hosts")
}

func buildAliases(configHome, host string) ([]byte, error) {
	files, err := sources(configHome, host, false)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString("[ -f \"$HOME/.bashrc\" ] && . \"$HOME/.bashrc\"\n")
	for _, file := range files {
		if file.found {
			out.WriteByte('\n')
			out.Write(file.data)
			if len(file.data) > 0 && file.data[len(file.data)-1] != '\n' {
				out.WriteByte('\n')
			}
		}
	}
	return out.Bytes(), nil
}

// hostFiles returns sorted exact host names, patterns, and ignored file names.
// Like a connection, it follows symlinks; dangling links and non-files are
// skipped.
func hostFiles(configHome string) (valid, patterns, ignored []string, err error) {
	dir := hostFilesDir(configHome)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil, fmt.Errorf("list host files: %w", err)
	}
	for _, entry := range entries {
		info, err := os.Stat(filepath.Join(dir, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, nil, fmt.Errorf("inspect host file %q: %w", entry.Name(), err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if validTargetPart(entry.Name(), false) {
			valid = append(valid, entry.Name())
		} else if validHostPattern(entry.Name()) {
			patterns = append(patterns, entry.Name())
		} else {
			ignored = append(ignored, entry.Name())
		}
	}
	return valid, patterns, ignored, nil
}

func validHostPattern(pattern string) bool {
	if !strings.ContainsAny(pattern, "*?") || pattern == "" || pattern[0] == '-' {
		return false
	}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' ||
			c == '*' || c == '?' {
			continue
		}
		return false
	}
	return true
}

func matchingHostPatterns(patterns []string, host string) []string {
	var matches []string
	for _, pattern := range patterns {
		if matchHostPattern(pattern, host) {
			matches = append(matches, pattern)
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		leftWildcards, leftLiterals := hostPatternSpecificity(matches[i])
		rightWildcards, rightLiterals := hostPatternSpecificity(matches[j])
		if leftWildcards != rightWildcards {
			return leftWildcards > rightWildcards
		}
		if leftLiterals != rightLiterals {
			return leftLiterals < rightLiterals
		}
		return matches[i] < matches[j]
	})
	return matches
}

func hostPatternSpecificity(pattern string) (wildcards, literals int) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '*' || pattern[i] == '?' {
			wildcards++
		} else {
			literals++
		}
	}
	return wildcards, literals
}

func matchHostPattern(pattern, host string) bool {
	patternIndex, hostIndex := 0, 0
	lastStar, starHostIndex := -1, 0
	for hostIndex < len(host) {
		if patternIndex < len(pattern) &&
			(pattern[patternIndex] == '?' || pattern[patternIndex] == host[hostIndex]) {
			patternIndex++
			hostIndex++
			continue
		}
		if patternIndex < len(pattern) && pattern[patternIndex] == '*' {
			lastStar = patternIndex
			starHostIndex = hostIndex
			patternIndex++
			continue
		}
		if lastStar >= 0 {
			patternIndex = lastStar + 1
			starHostIndex++
			hostIndex = starHostIndex
			continue
		}
		return false
	}
	for patternIndex < len(pattern) && pattern[patternIndex] == '*' {
		patternIndex++
	}
	return patternIndex == len(pattern)
}

// This intentionally recognizes only simple, single-line alias assignments.
var aliasLine = regexp.MustCompile(`^[ \t]*alias[ \t]+([a-zA-Z0-9_-]+)=`)

const noListingEntries = "  (none)\n"

var (
	plainFunctionLine = regexp.MustCompile(
		`^[ \t]*([a-zA-Z0-9_-]+)[ \t]*\([ \t]*\)[ \t]*(?:(\{).*$|(?:#.*)?$)`,
	)
	keywordFunctionLine = regexp.MustCompile(
		`^[ \t]*function[ \t]+([a-zA-Z0-9_-]+)[ \t]*(?:\([ \t]*\))?[ \t]*(?:(\{).*$|(?:#.*)?$)`,
	)
	functionOpeningBrace = regexp.MustCompile(`^[ \t]*\{(?:[ \t;#].*)?$`)
)

type aliasDefinition struct {
	name string
	line int
	text string
}

type aliasSource struct {
	source
	definitions         []aliasDefinition
	functionDefinitions []aliasDefinition
}

type aliasLocation struct {
	source *aliasSource
	line   int
}

type aliasOverride struct {
	name      string
	locations []aliasLocation
}

func isIgnorableFunctionLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "#")
}

func matchFunctionDeclaration(line string) (name string, complete, ok bool) {
	match := plainFunctionLine.FindStringSubmatch(line)
	if match == nil {
		match = keywordFunctionLine.FindStringSubmatch(line)
	}
	if match == nil {
		return "", false, false
	}
	return match[1], match[2] == "{", true
}

func scanFunctionDefinitions(data []byte) []aliasDefinition {
	var result []aliasDefinition
	var pending *aliasDefinition
	for index, line := range strings.Split(string(data), "\n") {
		if pending != nil {
			if isIgnorableFunctionLine(line) {
				continue
			}
			if functionOpeningBrace.MatchString(line) {
				result = append(result, *pending)
				pending = nil
				continue
			}
			pending = nil
		}

		name, complete, ok := matchFunctionDeclaration(line)
		if !ok {
			continue
		}
		definition := aliasDefinition{name: name, line: index + 1, text: line}
		if complete {
			result = append(result, definition)
		} else {
			pending = &definition
		}
	}
	return result
}

// scanSources reads the given sources and recognizes simple alias and
// function definitions without executing anything.
func scanSources(paths []source) ([]aliasSource, error) {
	files, err := readSources(paths)
	if err != nil {
		return nil, err
	}
	result := make([]aliasSource, len(files))
	for i, file := range files {
		result[i].source = file
		lines := strings.Split(string(file.data), "\n")
		for index, line := range lines {
			if match := aliasLine.FindStringSubmatch(line); match != nil {
				result[i].definitions = append(result[i].definitions,
					aliasDefinition{name: match[1], line: index + 1, text: line})
			}
		}
		result[i].functionDefinitions = scanFunctionDefinitions(file.data)
	}
	return result, nil
}

// findOverrides returns names defined more than once, sorted by name. Their
// locations follow load order, so the last location wins.
func findOverrides(files []aliasSource) []aliasOverride {
	return findDefinitionOverrides(files, func(file *aliasSource) []aliasDefinition {
		return file.definitions
	})
}

func findFunctionOverrides(files []aliasSource) []aliasOverride {
	return findDefinitionOverrides(files, func(file *aliasSource) []aliasDefinition {
		return file.functionDefinitions
	})
}

func findDefinitionOverrides(files []aliasSource, definitions func(*aliasSource) []aliasDefinition) []aliasOverride {
	byName := make(map[string][]aliasLocation)
	for i := range files {
		for _, definition := range definitions(&files[i]) {
			byName[definition.name] = append(byName[definition.name],
				aliasLocation{source: &files[i], line: definition.line})
		}
	}
	var result []aliasOverride
	for name, locations := range byName {
		if len(locations) > 1 {
			result = append(result, aliasOverride{name: name, locations: locations})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].name < result[j].name })
	return result
}

func writeAliasSource(text *strings.Builder, file aliasSource) {
	fmt.Fprintf(text, "=== %s (%s) ===\n", file.name, file.path)
	if !file.found {
		text.WriteString("  (not found)\n\n")
		return
	}

	text.WriteString("Aliases:\n")
	if len(file.definitions) == 0 {
		text.WriteString(noListingEntries)
	}
	for _, definition := range file.definitions {
		fmt.Fprintln(text, definition.text)
	}

	text.WriteString("\nFunctions:\n")
	if len(file.functionDefinitions) == 0 {
		text.WriteString(noListingEntries)
	}
	for _, definition := range file.functionDefinitions {
		fmt.Fprintf(text, "  %s (line %d)\n", definition.name, definition.line)
	}
	text.WriteByte('\n')
}

func writeHostFileOverview(text *strings.Builder, configHome string) error {
	text.WriteString("=== Available host-specific files ===\n")
	names, patterns, ignored, err := hostFiles(configHome)
	if err != nil {
		return err
	}
	for _, name := range names {
		fmt.Fprintf(text, "  %s\n", name)
	}
	if len(names) == 0 {
		text.WriteString(noListingEntries)
	}
	text.WriteString("\n=== Available host-specific patterns ===\n")
	for _, pattern := range patterns {
		fmt.Fprintf(text, "  %s\n", pattern)
	}
	if len(patterns) == 0 {
		text.WriteString(noListingEntries)
	}
	if len(ignored) > 0 {
		text.WriteString("\n=== Ignored host files (invalid target names, never loaded) ===\n")
		for _, name := range ignored {
			fmt.Fprintf(text, "  %q\n", name)
		}
		text.WriteString("Use ASCII host names; patterns may also contain '*' and '?'.\n")
	}
	text.WriteString("\nTip: ssha list <host> shows remote-relevant definitions only.\n")
	return nil
}

func writeOverrideOverview(text *strings.Builder, heading string, overrides []aliasOverride) {
	if len(overrides) == 0 {
		return
	}
	fmt.Fprintf(text, "\n=== %s ===\n", heading)
	for _, override := range overrides {
		labels := make([]string, len(override.locations))
		for i, location := range override.locations {
			labels[i] = location.source.name
		}
		fmt.Fprintf(text, "  '%s': %s (last definition wins within its context)\n",
			override.name, strings.Join(labels, " -> "))
	}
}

func listAliases(out io.Writer, configHome, host string) error {
	paths, err := sourcePaths(configHome, host, host == "")
	if err != nil {
		return err
	}
	files, err := scanSources(paths)
	if err != nil {
		return err
	}
	var text strings.Builder
	for _, file := range files {
		writeAliasSource(&text, file)
	}
	if host == "" {
		if err := writeHostFileOverview(&text, configHome); err != nil {
			return err
		}
	}
	aliasOverrideHeading := "Overrides (remote load order)"
	functionOverrideHeading := "Function overrides (remote load order)"
	if host == "" {
		aliasOverrideHeading = "Overrides (source overview; local and remote contexts differ)"
		functionOverrideHeading = "Function overrides (source overview; local and remote contexts differ)"
	}
	writeOverrideOverview(&text, aliasOverrideHeading, findOverrides(files))
	writeOverrideOverview(&text, functionOverrideHeading, findFunctionOverrides(files))
	_, err = io.WriteString(out, text.String())
	return err
}

type aliasListJSON struct {
	SchemaVersion     int                 `json:"schema_version"`
	Host              *string             `json:"host"`
	Sources           []aliasJSONSource   `json:"sources"`
	Aliases           []aliasJSONAlias    `json:"aliases"`
	Overrides         []aliasJSONOverride `json:"overrides"`
	Functions         []aliasJSONAlias    `json:"functions"`
	FunctionOverrides []aliasJSONOverride `json:"function_overrides"`
	HostFiles         []string            `json:"host_files"`
	PatternFiles      []string            `json:"pattern_files"`
	IgnoredHostFiles  []string            `json:"ignored_host_files"`
}

type aliasJSONSource struct {
	Context      string `json:"context"`
	Path         string `json:"path"`
	Exists       bool   `json:"exists"`
	LoadPosition int    `json:"load_position"`
}

type aliasJSONLocation struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type aliasJSONAlias struct {
	Name    string            `json:"name"`
	Context string            `json:"context"`
	Source  aliasJSONLocation `json:"source"`
}

type aliasJSONOverride struct {
	Name        string              `json:"name"`
	Context     string              `json:"context"`
	Definitions []aliasJSONLocation `json:"definitions"`
	Winner      aliasJSONLocation   `json:"winner"`
}

type aliasContext struct {
	name  string
	files []aliasSource
}

func listAliasContexts(configHome, host string) ([]aliasContext, error) {
	if host != "" {
		paths, err := sourcePaths(configHome, host, false)
		if err != nil {
			return nil, err
		}
		files, err := scanSources(paths)
		if err != nil {
			return nil, err
		}
		return []aliasContext{{name: "remote", files: files}}, nil
	}

	localFiles, err := scanSources(namedSources(configHome, localSourceNames))
	if err != nil {
		return nil, err
	}
	remotePaths, err := sourcePaths(configHome, "", false)
	if err != nil {
		return nil, err
	}
	remoteFiles, err := scanSources(remotePaths)
	if err != nil {
		return nil, err
	}
	return []aliasContext{
		{name: "local", files: localFiles},
		{name: "remote", files: remoteFiles},
	}, nil
}

func jsonOverrides(context string, overrides []aliasOverride) []aliasJSONOverride {
	result := make([]aliasJSONOverride, 0, len(overrides))
	for _, override := range overrides {
		definitions := make([]aliasJSONLocation, len(override.locations))
		for i, location := range override.locations {
			definitions[i] = aliasJSONLocation{Path: location.source.name, Line: location.line}
		}
		result = append(result, aliasJSONOverride{
			Name:        override.name,
			Context:     context,
			Definitions: definitions,
			Winner:      definitions[len(definitions)-1],
		})
	}
	return result
}

func appendAliasJSONContext(result *aliasListJSON, context aliasContext) {
	for position, file := range context.files {
		result.Sources = append(result.Sources, aliasJSONSource{
			Context:      context.name,
			Path:         file.name,
			Exists:       file.found,
			LoadPosition: position + 1,
		})
		for _, definition := range file.definitions {
			result.Aliases = append(result.Aliases, aliasJSONAlias{
				Name: definition.name, Context: context.name,
				Source: aliasJSONLocation{Path: file.name, Line: definition.line},
			})
		}
		for _, definition := range file.functionDefinitions {
			result.Functions = append(result.Functions, aliasJSONAlias{
				Name: definition.name, Context: context.name,
				Source: aliasJSONLocation{Path: file.name, Line: definition.line},
			})
		}
	}
	result.Overrides = append(result.Overrides, jsonOverrides(context.name, findOverrides(context.files))...)
	result.FunctionOverrides = append(result.FunctionOverrides,
		jsonOverrides(context.name, findFunctionOverrides(context.files))...)
}

func listAliasesJSON(out io.Writer, configHome, host string) error {
	result := aliasListJSON{
		SchemaVersion:     1,
		Sources:           []aliasJSONSource{},
		Aliases:           []aliasJSONAlias{},
		Overrides:         []aliasJSONOverride{},
		Functions:         []aliasJSONAlias{},
		FunctionOverrides: []aliasJSONOverride{},
		HostFiles:         []string{},
		PatternFiles:      []string{},
		IgnoredHostFiles:  []string{},
	}
	if host != "" {
		result.Host = &host
	}

	contexts, err := listAliasContexts(configHome, host)
	if err != nil {
		return err
	}
	for _, context := range contexts {
		appendAliasJSONContext(&result, context)
	}

	if host == "" {
		names, patterns, ignored, err := hostFiles(configHome)
		if err != nil {
			return err
		}
		result.HostFiles = append(result.HostFiles, names...)
		result.PatternFiles = append(result.PatternFiles, patterns...)
		result.IgnoredHostFiles = append(result.IgnoredHostFiles, ignored...)
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("encode alias listing: %w", err)
	}
	encoded = append(encoded, '\n')
	_, err = out.Write(encoded)
	return err
}
