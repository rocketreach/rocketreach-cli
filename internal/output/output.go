// Package output renders command results as JSON or human-readable tables.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"golang.org/x/term"
)

// Format is an output format for --output.
type Format string

// Output formats. Auto picks Table or JSON depending on whether stdout is a terminal.
const (
	Auto  Format = "auto"
	JSON  Format = "json"
	Table Format = "table"
)

// Resolve turns the --output flag into a concrete format. "auto" means a
// table on an interactive terminal and JSON when piped.
func Resolve(flag string, w io.Writer) (Format, error) {
	switch Format(flag) {
	case JSON, Table:
		return Format(flag), nil
	case Auto, "":
		if IsTerminal(w) {
			return Table, nil
		}
		return JSON, nil
	}
	return "", fmt.Errorf("invalid --output %q (want auto, json or table)", flag)
}

// IsTerminal reports whether w is an interactive terminal.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// PrintJSON writes a raw JSON document indented, keeping every field as the
// API sent it.
func PrintJSON(w io.Writer, raw []byte) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return err
	}
	buf.WriteByte('\n')
	_, err := buf.WriteTo(w)
	return err
}

// KV prints aligned key/value rows, skipping rows with empty values.
func KV(w io.Writer, rows [][2]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		if r[1] == "" {
			continue
		}
		fmt.Fprintf(tw, "%s:\t%s\n", r[0], r[1])
	}
	return tw.Flush()
}

// Rows prints a table with a header row.
func Rows(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	return tw.Flush()
}

// Section prints a blank line and a heading, for multi-part table output.
func Section(w io.Writer, title string) {
	fmt.Fprintf(w, "\n%s\n", title)
}
