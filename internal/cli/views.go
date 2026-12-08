package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Table output decodes API responses into view types whose scalars are all
// flex, so a type mismatch between the spec and the live API (an int that
// arrives as a string, say) never breaks rendering. JSON output always prints
// the raw response instead.

// flex accepts any JSON scalar and keeps its text form.
type flex string

func (f *flex) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = flex(s)
		return nil
	}
	*f = flex(strings.TrimSpace(string(b)))
	return nil
}

func (f flex) String() string { return string(f) }

// lenient wraps a nested view section. If the API sends a different shape
// than the spec describes (an array instead of an object, say), the section
// is left empty rather than failing the whole table.
type lenient[T any] struct{ V T }

func (l *lenient[T]) UnmarshalJSON(b []byte) error {
	_ = json.Unmarshal(b, &l.V)
	return nil
}

func firstNonEmpty(vals ...flex) string {
	for _, v := range vals {
		if v != "" {
			return string(v)
		}
	}
	return ""
}

func joinNonEmpty(sep string, parts ...flex) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, string(p))
		}
	}
	return strings.Join(out, sep)
}

// truncate collapses whitespace and cuts s to n runes, ending in "…" when cut.
func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func decodeJSON(body []byte, v any) error {
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
