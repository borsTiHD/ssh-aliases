package ssha

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
)

func listSSHHosts(out io.Writer, home, format string) error {
	hosts, err := sshConfigHosts(home)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	switch format {
	case "json":
		result := struct {
			SchemaVersion int       `json:"schema_version"`
			Hosts         []sshHost `json:"hosts"`
		}{SchemaVersion: 1, Hosts: hosts}
		if err := json.NewEncoder(&output).Encode(result); err != nil {
			return fmt.Errorf("encode SSH hosts: %w", err)
		}
	case "plain":
		for _, host := range hosts {
			fmt.Fprintln(&output, host.Name)
		}
	default:
		table := tabwriter.NewWriter(&output, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "HOST\tSOURCE")
		for _, host := range hosts {
			sources := make([]string, 0, len(host.Sources))
			for _, source := range host.Sources {
				path := source.Path
				if strings.ContainsFunc(path, func(character rune) bool { return !unicode.IsPrint(character) }) {
					path = strconv.QuoteToASCII(path)
				}
				sources = append(sources, fmt.Sprintf("%s:%d", path, source.Line))
			}
			fmt.Fprintf(table, "%s\t%s\n", host.Name, strings.Join(sources, ", "))
		}
		if err := table.Flush(); err != nil {
			return fmt.Errorf("format SSH hosts: %w", err)
		}
	}
	if _, err := output.WriteTo(out); err != nil {
		return fmt.Errorf("write SSH hosts: %w", err)
	}
	return nil
}
