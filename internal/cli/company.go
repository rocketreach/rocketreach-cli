package cli

import (
	"io"
	"net/http"
	"strconv"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"
)

func newCompanyCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "company",
		Short: "Look up and search for companies",
	}
	cmd.AddCommand(newCompanyLookupCmd(a, false), newCompanySearchCmd(a, false))
	return cmd
}

// newCompanyLookupCmd builds `company lookup`, or with universal set,
// `universal company lookup`, which uses universal credits.
func newCompanyLookupCmd(a *app, universal bool) *cobra.Command {
	var domain, name, linkedin, ticker string
	var id int
	cmd := &cobra.Command{
		Use:   "lookup",
		Short: "Look up a company",
		Example: `  rocketreach company lookup --domain rocketreach.co
  rocketreach company lookup --ticker AAPL -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var fields [][2]string
			add := func(cond bool, field, val string) {
				if cond {
					fields = append(fields, [2]string{field, val})
				}
			}
			add(domain != "", "domain", domain)
			add(name != "", "name", name)
			add(linkedin != "", "linkedin_url", linkedin)
			add(ticker != "", "ticker", ticker)
			add(cmd.Flags().Changed("id"), "id", strconv.Itoa(id))
			if len(fields) == 0 {
				return usageError("specify one of --domain, --name, --id, --linkedin or --ticker")
			}

			var params any = &rocketreach.CreateCompanyLookupParams{}
			if universal {
				params = &rocketreach.CreateUniversalCompanyLookupParams{}
			}
			for _, kv := range fields {
				if err := setByJSONName(params, kv[0], []string{kv[1]}); err != nil {
					return err
				}
			}

			c, err := a.client()
			if err != nil {
				return err
			}
			var resp *http.Response
			switch p := params.(type) {
			case *rocketreach.CreateUniversalCompanyLookupParams:
				resp, err = c.CreateUniversalCompanyLookup(cmd.Context(), p) //nolint:bodyclose // readResponse closes it
			case *rocketreach.CreateCompanyLookupParams:
				resp, err = c.CreateCompanyLookup(cmd.Context(), p) //nolint:bodyclose // readResponse closes it
			}
			body, _, err := readResponse(resp, err)
			if err != nil {
				return err
			}
			var co companyView
			if err := decodeJSON(body, &co); err != nil {
				return err
			}
			return a.render(body, func(w io.Writer) error { return printCompany(w, co) })
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&domain, "domain", "", "company web domain (preferred)")
	fl.StringVar(&name, "name", "", "company name")
	fl.IntVar(&id, "id", 0, "RocketReach company ID")
	fl.StringVar(&linkedin, "linkedin", "", "company LinkedIn URL")
	fl.StringVar(&ticker, "ticker", "", "stock ticker")
	return cmd
}
