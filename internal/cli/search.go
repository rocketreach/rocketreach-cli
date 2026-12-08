package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

// shortcut is a friendly flag for a commonly used search query field.
type shortcut struct{ flag, field, help string }

var personShortcuts = []shortcut{
	{"name", "name", "person name"},
	{"title", "current_title", "current job title"},
	{"employer", "employer", "current employer"},
	{"location", "geo", `location, e.g. "San Francisco, CA" or "United States"`},
	{"company-domain", "company_domain", "employer's domain"},
	{"industry", "company_industry", "employer's industry"},
	{"company-size", "company_size", `employer headcount range, e.g. "51-200"`},
	{"department", "department", "department"},
	{"management-level", "management_levels", "management level"},
	{"skill", "skills", "skill"},
	{"keyword", "keyword", "free-text keyword (single value)"},
}

var companyShortcuts = []shortcut{
	{"name", "name", "company name"},
	{"domain", "domain", "company domain"},
	{"industry", "industry", "industry"},
	{"location", "geo", "headquarters location"},
	{"employees", "employees", `headcount range, e.g. "51-200"`},
	{"revenue", "revenue", "revenue range"},
	{"techstack", "techstack", "technology used"},
	{"keyword", "keyword", "free-text keyword"},
}

type searchFlags struct {
	shortcuts []shortcut
	values    map[string]*[]string
	filters   []string
	start     int
	pageSize  int
	orderBy   string
}

// addSearchFlags registers query and paging flags and documents every
// available filter field in the command's help.
func addSearchFlags(cmd *cobra.Command, shortcuts []shortcut, queryType reflect.Type) *searchFlags {
	s := &searchFlags{shortcuts: shortcuts, values: map[string]*[]string{}}
	fl := cmd.Flags()
	for _, sc := range shortcuts {
		v := new([]string)
		s.values[sc.flag] = v
		fl.StringArrayVar(v, sc.flag, nil, sc.help+" (repeatable)")
	}
	fl.StringArrayVar(&s.filters, "filter", nil, "any query field as field=value (repeatable; see the field list above)")
	fl.IntVar(&s.start, "start", 0, "index of the first result, counting from 1")
	fl.IntVar(&s.pageSize, "page-size", 0, "results per page, 1-100")
	fl.StringVar(&s.orderBy, "order-by", "", "relevance, popularity or score")

	cmd.Long += "\n\nRepeat a flag to match any of several values. Every query field can be set with\n--filter field=value. Available fields:\n\n" +
		wrapList(settableFields(queryType), "  ", 88)
	return s
}

func (s *searchFlags) buildQuery(q any) error {
	n := 0
	for _, sc := range s.shortcuts {
		vals := *s.values[sc.flag]
		if len(vals) == 0 {
			continue
		}
		if err := setByJSONName(q, sc.field, vals); err != nil {
			return usageError("--%s: %v", sc.flag, err)
		}
		n++
	}
	if err := applyFilters(q, s.filters); err != nil {
		return err
	}
	if n+len(s.filters) == 0 {
		return usageError("specify at least one search filter")
	}
	return nil
}

func (s *searchFlags) paging(cmd *cobra.Command) (start, pageSize *int, orderBy *rocketreach.OrderByEnum, err error) {
	if cmd.Flags().Changed("start") {
		start = &s.start
	}
	if cmd.Flags().Changed("page-size") {
		pageSize = &s.pageSize
	}
	if s.orderBy != "" {
		o := rocketreach.OrderByEnum(s.orderBy)
		if !o.Valid() {
			return nil, nil, nil, usageError("invalid --order-by %q (want relevance, popularity or score)", s.orderBy)
		}
		orderBy = &o
	}
	return start, pageSize, orderBy, nil
}

// newPersonSearchCmd builds `person search`, or with universal set,
// `universal person search`, which uses universal credits.
func newPersonSearchCmd(a *app, universal bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search for people",
		Long:  "Search for people. Results include names and titles, not contact info; use lookup for that.",
		Example: `  rocketreach person search --title CTO --employer Acme
  rocketreach person search --title "VP Sales" --location "United States" --filter company_size=51-200 --page-size 50`,
		Args: cobra.NoArgs,
	}
	s := addSearchFlags(cmd, personShortcuts, reflect.TypeFor[rocketreach.PersonQuery]())
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		var q rocketreach.PersonQuery
		if err := s.buildQuery(&q); err != nil {
			return err
		}
		start, size, order, err := s.paging(cmd)
		if err != nil {
			return err
		}
		c, err := a.client()
		if err != nil {
			return err
		}
		var resp *http.Response
		if universal {
			resp, err = c.CreateUniversalPersonSearch(cmd.Context(), rocketreach.APIUniversalCreditsSearchInput{Query: &q, Start: start, PageSize: size, OrderBy: order}) //nolint:bodyclose // readResponse closes it
		} else {
			resp, err = c.CreatePersonSearch(cmd.Context(), rocketreach.APISearchInput{Query: &q, Start: start, PageSize: size, OrderBy: order}) //nolint:bodyclose // readResponse closes it
		}
		body, _, err := readResponse(resp, err)
		if err != nil {
			return err
		}
		return a.renderSearch(body, func(w io.Writer, items []json.RawMessage) error {
			return printProfileRows(w, items, false)
		})
	}
	return cmd
}

// newCompanySearchCmd builds `company search`, or with universal set,
// `universal company search`, which uses universal credits.
func newCompanySearchCmd(a *app, universal bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search for companies",
		Long:  "Search for companies.",
		Example: `  rocketreach company search --industry "Computer Software" --location "Seattle, WA"
  rocketreach company search --filter techstack=Snowflake --employees 201-500`,
		Args: cobra.NoArgs,
	}
	s := addSearchFlags(cmd, companyShortcuts, reflect.TypeFor[rocketreach.CompanyQuery]())
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		var q rocketreach.CompanyQuery
		if err := s.buildQuery(&q); err != nil {
			return err
		}
		start, size, order, err := s.paging(cmd)
		if err != nil {
			return err
		}
		c, err := a.client()
		if err != nil {
			return err
		}
		var resp *http.Response
		if universal {
			resp, err = c.CreateUniversalCompanySearch(cmd.Context(), rocketreach.APIUniversalCreditsPublicCompiledCompanySearchInput{Query: &q, Start: start, PageSize: size, OrderBy: order}) //nolint:bodyclose // readResponse closes it
		} else {
			resp, err = c.CreateCompanySearch(cmd.Context(), rocketreach.APIPublicCompiledCompanySearchInput{Query: &q, Start: start, PageSize: size, OrderBy: order}) //nolint:bodyclose // readResponse closes it
		}
		body, _, err := readResponse(resp, err)
		if err != nil {
			return err
		}
		return a.renderSearch(body, printCompanyRows)
	}
	return cmd
}

// renderSearch prints search results. The spec declares a bare array, but the
// results may also come wrapped in an object alongside pagination info, so
// both shapes are accepted.
func (a *app) renderSearch(body []byte, rows func(io.Writer, []json.RawMessage) error) error {
	return a.render(body, func(w io.Writer) error {
		items, extra, err := searchItems(body)
		if err != nil {
			return err
		}
		if err := rows(w, items); err != nil {
			return err
		}
		if p, ok := extra["pagination"]; ok {
			var m map[string]flex
			if json.Unmarshal(p, &m) == nil && len(m) > 0 {
				keys := make([]string, 0, len(m))
				for k := range m {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				var parts []string
				for _, k := range keys {
					parts = append(parts, fmt.Sprintf("%s=%s", k, m[k]))
				}
				output.Section(w, "Pagination: "+strings.Join(parts, " "))
			}
		}
		return nil
	})
}

func searchItems(body []byte) ([]json.RawMessage, map[string]json.RawMessage, error) {
	var items []json.RawMessage
	if t := bytes.TrimSpace(body); len(t) > 0 && t[0] == '[' {
		return items, nil, decodeJSON(t, &items)
	}
	var obj map[string]json.RawMessage
	if err := decodeJSON(body, &obj); err != nil {
		return nil, nil, err
	}
	for _, k := range []string{"profiles", "companies", "results", "data"} {
		if raw, ok := obj[k]; ok {
			delete(obj, k)
			return items, obj, decodeJSON(raw, &items)
		}
	}
	return nil, nil, fmt.Errorf("unrecognized search response; use -o json to see it")
}
