package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

// newUniversalCmd groups the universal-credit API's commands, which mirror the
// legacy ones under universal person and universal company.
func newUniversalCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "universal",
		Short: "Universal-credit API commands",
		Long: `Commands for the universal-credit API (/universal/*). These use universal credits
instead of the legacy per-type credits, and add signals and selective reveals.`,
	}

	person := &cobra.Command{Use: "person", Short: "People, using universal credits"}
	person.AddCommand(
		newPersonLookupCmd(a, true),
		newStatusCmd(a, universalStatus),
		newPersonSearchCmd(a, true),
		newBulkLookupCmd(a, true),
		newPersonSignalsCmd(a),
	)

	company := &cobra.Command{Use: "company", Short: "Companies, using universal credits"}
	company.AddCommand(
		newCompanyLookupCmd(a, true),
		newCompanySearchCmd(a, true),
		newCompanySignalsCmd(a),
	)

	cmd.AddCommand(newUniversalAccountCmd(a), person, company)
	return cmd
}

func newUniversalAccountCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "account",
		Short: "Show universal-credit account details and usage",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			body, _, err := readResponse(c.GetUniversalAccount(cmd.Context())) //nolint:bodyclose // readResponse closes it
			if err != nil {
				return err
			}
			return a.render(body, func(w io.Writer) error {
				var u struct {
					ID               flex `json:"id"`
					FirstName        flex `json:"first_name"`
					LastName         flex `json:"last_name"`
					Email            flex `json:"email"`
					State            flex `json:"state"`
					DailyAPILimit    flex `json:"daily_api_limit"`
					DailyAPINumCalls flex `json:"daily_api_num_calls"`
					Plan             lenient[struct {
						Name flex `json:"name"`
					}] `json:"plan"`
					CreditUsage lenient[struct {
						Allocated flex `json:"credits_allocated"`
						Used      flex `json:"credits_used"`
						Remaining flex `json:"credits_remaining"`
					}] `json:"credit_usage"`
					ByAction lenient[[]struct {
						Action    flex `json:"credit_action"`
						Used      flex `json:"credits_used"`
						Attempted flex `json:"attempted_count"`
						Succeeded flex `json:"succeeded_count"`
					}] `json:"credit_usage_by_action"`
				}
				if err := decodeJSON(body, &u); err != nil {
					return err
				}
				if err := output.KV(w, [][2]string{
					{"Name", joinNonEmpty(" ", u.FirstName, u.LastName)},
					{"Email", u.Email.String()},
					{"ID", u.ID.String()},
					{"State", u.State.String()},
					{"Plan", u.Plan.V.Name.String()},
					{"Credits allocated", u.CreditUsage.V.Allocated.String()},
					{"Credits used", u.CreditUsage.V.Used.String()},
					{"Credits remaining", u.CreditUsage.V.Remaining.String()},
					{"API calls today", joinNonEmpty(" / ", u.DailyAPINumCalls, u.DailyAPILimit)},
				}); err != nil {
					return err
				}
				if len(u.ByAction.V) == 0 {
					return nil
				}
				output.Section(w, "Usage by action")
				var rows [][]string
				for _, r := range u.ByAction.V {
					rows = append(rows, []string{r.Action.String(), r.Used.String(), r.Attempted.String(), r.Succeeded.String()})
				}
				return output.Rows(w, []string{"ACTION", "CREDITS", "ATTEMPTED", "SUCCEEDED"}, rows)
			})
		},
	}
}
