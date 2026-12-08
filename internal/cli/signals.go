package cli

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

const (
	personSignalCategories = "all_signals, job_change_signal, company_news_signal, company_job_posting_signal,\n" +
		"company_sec_filing_signal, company_website_intelligence_signal, company_product_review_signal,\n" +
		"company_seo_website_traffic_signal, company_intent (paid intent plan only)"
	companySignalCategories = "all_signals, news_signal, job_posting_signal, sec_filing_signal,\n" +
		"website_intelligence_signal, product_review_signal, seo_website_traffic_signal,\n" +
		"intent (paid intent plan only)"
)

type signalFlags struct {
	ids              []int
	linkedin, domain []string
	categories       []string
	types            []string
	since            string
	limit            int
}

func (s *signalFlags) register(cmd *cobra.Command, company bool) {
	fl := cmd.Flags()
	fl.IntSliceVar(&s.ids, "id", nil, "RocketReach ID (repeatable)")
	fl.StringArrayVar(&s.linkedin, "linkedin", nil, "LinkedIn URL (repeatable)")
	if company {
		fl.StringArrayVar(&s.domain, "domain", nil, "company domain (repeatable)")
	}
	fl.StringSliceVar(&s.categories, "category", nil, "signal category (repeatable or comma-separated)")
	fl.StringArrayVar(&s.types, "type", nil, "signal type within the categories, e.g. \"Promotion\" (repeatable)")
	fl.StringVar(&s.since, "since", "", "earliest event date, YYYY-MM-DD (default: one month ago)")
	fl.IntVar(&s.limit, "limit", 0, "most events per category per entity")
}

// apply copies the flags into a PersonSignalsInput or CompanySignalsInput.
func (s *signalFlags) apply(cmd *cobra.Command, body any) error {
	if len(s.ids)+len(s.linkedin)+len(s.domain) == 0 {
		return usageError("specify at least one entity with --id, --linkedin or --domain")
	}
	set := func(field string, vals []string) error {
		if len(vals) == 0 {
			return nil
		}
		if err := setByJSONName(body, field, vals); err != nil {
			return usageError("%v", err)
		}
		return nil
	}
	var ids []string
	for _, id := range s.ids {
		ids = append(ids, strconv.Itoa(id))
	}
	for field, vals := range map[string][]string{
		"ids": ids, "linkedin_urls": s.linkedin, "domains": s.domain,
		"signal_category": s.categories, "signal_type": s.types,
	} {
		if err := set(field, vals); err != nil {
			return err
		}
	}
	if cmd.Flags().Changed("limit") {
		if err := set("limit", []string{strconv.Itoa(s.limit)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *signalFlags) startDate() (*openapi_types.Date, error) {
	if s.since == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, s.since)
	if err != nil {
		return nil, usageError("--since must be YYYY-MM-DD")
	}
	return &openapi_types.Date{Time: t}, nil
}

func newPersonSignalsCmd(a *app) *cobra.Command {
	var s signalFlags
	cmd := &cobra.Command{
		Use:   "signals",
		Short: "Get recent signals (job changes, company news, …) for people",
		Long:  "Get recent signals for as many as 25 people.\n\nCategories:\n  " + strings.ReplaceAll(personSignalCategories, "\n", "\n  "),
		Example: `  rocketreach universal person signals --id 123456 --category job_change_signal
  rocketreach universal person signals --linkedin https://www.linkedin.com/in/someone --category all_signals --since 2026-09-01`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var body rocketreach.PersonSignalsInput
			if err := s.apply(cmd, &body); err != nil {
				return err
			}
			var err error
			if body.StartDate, err = s.startDate(); err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			return a.renderSignals(c.CreateUniversalPersonSignals(cmd.Context(), body)) //nolint:bodyclose // renderSignals closes it
		},
	}
	s.register(cmd, false)
	return cmd
}

func newCompanySignalsCmd(a *app) *cobra.Command {
	var s signalFlags
	cmd := &cobra.Command{
		Use:   "signals",
		Short: "Get recent signals (news, hiring, filings, …) for companies",
		Long:  "Get recent signals for as many as 25 companies.\n\nCategories:\n  " + strings.ReplaceAll(companySignalCategories, "\n", "\n  "),
		Example: `  rocketreach universal company signals --domain rocketreach.co --category news_signal
  rocketreach universal company signals --domain acme.com --category job_posting_signal --type "Engineering Roles"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var body rocketreach.CompanySignalsInput
			if err := s.apply(cmd, &body); err != nil {
				return err
			}
			var err error
			if body.StartDate, err = s.startDate(); err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			return a.renderSignals(c.CreateUniversalCompanySignals(cmd.Context(), body)) //nolint:bodyclose // renderSignals closes it
		},
	}
	s.register(cmd, true)
	return cmd
}

type signalsView struct {
	CreditsCharged flex  `json:"credits_charged"`
	StartDate      flex  `json:"start_date"`
	EndDate        flex  `json:"end_date"`
	Unmatched      []any `json:"unmatched"`
	Results        []struct {
		ID      flex `json:"id"`
		Name    flex `json:"name"`
		Domain  flex `json:"domain"`
		Signals []struct {
			Timestamp flex `json:"timestamp"`
			Category  flex `json:"category"`
			Type      flex `json:"type"`
			Signal    flex `json:"signal"`
		} `json:"signals"`
	} `json:"results"`
}

func (a *app) renderSignals(resp *http.Response, err error) error {
	body, _, err := readResponse(resp, err)
	if err != nil {
		return err
	}
	return a.render(body, func(w io.Writer) error {
		var v signalsView
		if err := decodeJSON(body, &v); err != nil {
			return err
		}
		var rows [][]string
		for _, r := range v.Results {
			entity := firstNonEmpty(r.Name, r.Domain, r.ID)
			for _, s := range r.Signals {
				date := s.Timestamp.String()
				if len(date) > 10 {
					date = date[:10]
				}
				rows = append(rows, []string{entity, date, s.Category.String(), s.Type.String(), truncate(s.Signal.String(), 80)})
			}
		}
		if err := output.Rows(w, []string{"ENTITY", "DATE", "CATEGORY", "TYPE", "SIGNAL"}, rows); err != nil {
			return err
		}
		output.Section(w, fmt.Sprintf("%d events from %s to %s. Credits charged: %s. Unmatched entities: %d.",
			len(rows), v.StartDate, v.EndDate, v.CreditsCharged, len(v.Unmatched)))
		return nil
	})
}
