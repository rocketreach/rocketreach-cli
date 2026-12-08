package cli

import (
	"net/http"
	"strings"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"
)

func newPersonCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "person",
		Short: "Look up and search for people",
	}
	cmd.AddCommand(
		newPersonLookupCmd(a, false),
		newStatusCmd(a, legacyStatus),
		newPersonSearchCmd(a, false),
		newBulkLookupCmd(a, false),
	)
	return cmd
}

// revealFields maps --reveal values to universal lookup fields.
var revealFields = map[string]string{
	"professional-email": "reveal_professional_email",
	"personal-email":     "reveal_personal_email",
	"phone":              "reveal_phone",
	"detailed":           "reveal_detailed_person_enrichment",
	"healthcare":         "reveal_healthcare_enrichment",
}

func revealNames() []string {
	return []string{"professional-email", "personal-email", "phone", "detailed", "healthcare"}
}

// newPersonLookupCmd builds `person lookup`, or with universal set,
// `universal person lookup`, which uses universal credits and --reveal.
func newPersonLookupCmd(a *app, universal bool) *cobra.Command {
	var f lookupFlags
	var lookupType string
	var withCompany bool
	var reveal []string

	cmd := &cobra.Command{
		Use:   "lookup",
		Short: "Look up a person's contact info",
		Long:  "Look up a person's contact info.\n\n" + lookupLong,
		Args:  cobra.NoArgs,
	}
	if universal {
		cmd.Example = `  rocketreach universal person lookup --email jamie@rocketreach.co --reveal professional-email,phone --wait`
	} else {
		cmd.Example = `  rocketreach person lookup --email jamie@rocketreach.co
  rocketreach person lookup --linkedin https://www.linkedin.com/in/someone --wait
  rocketreach person lookup --name "Jamie Gullbrand" --employer RocketReach --with-company -o json`
	}

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		// Build params before creating the client, so usage errors don't need an API key.
		var params any
		switch {
		case universal:
			params = &rocketreach.CreateUniversalPersonLookupParams{}
		case withCompany:
			params = &rocketreach.CreatePersonAndCompanyLookupParams{}
		default:
			params = &rocketreach.CreatePersonLookupParams{}
		}
		if err := f.apply(cmd, params); err != nil {
			return err
		}
		if lookupType != "" {
			if err := setByJSONName(params, "lookup_type", []string{lookupType}); err != nil {
				return usageError("--lookup-type: %v", err)
			}
		}
		for _, r := range reveal {
			field, ok := revealFields[r]
			if !ok {
				return usageError("invalid --reveal %q (want %s)", r, strings.Join(revealNames(), ", "))
			}
			if err := setByJSONName(params, field, []string{"true"}); err != nil {
				return err
			}
		}

		c, err := a.client()
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		var resp *http.Response
		status := legacyStatus(c)
		switch p := params.(type) {
		case *rocketreach.CreateUniversalPersonLookupParams:
			resp, err = c.CreateUniversalPersonLookup(ctx, p) //nolint:bodyclose // readResponse closes it
			status = universalStatus(c)
		case *rocketreach.CreatePersonAndCompanyLookupParams:
			resp, err = c.CreatePersonAndCompanyLookup(ctx, p) //nolint:bodyclose // readResponse closes it
		case *rocketreach.CreatePersonLookupParams:
			resp, err = c.CreatePersonLookup(ctx, p) //nolint:bodyclose // readResponse closes it
		}
		body, hdr, err := readResponse(resp, err)
		if err != nil {
			return err
		}
		return a.finishLookup(ctx, body, hdr, f.waitFlags, status)
	}

	f.register(cmd)
	if universal {
		cmd.Flags().StringSliceVar(&reveal, "reveal", nil, "data to reveal (costs credits): "+strings.Join(revealNames(), ", "))
	} else {
		cmd.Flags().StringVar(&lookupType, "lookup-type", "", "standard, premium, bulk, phone or enrich")
		cmd.Flags().BoolVar(&withCompany, "with-company", false, "also return the current employer's company details")
	}
	return cmd
}
