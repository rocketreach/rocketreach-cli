package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

func newEmailCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "email",
		Short: "Verify email addresses",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "verify EMAIL...",
		Short: "Check whether email addresses can receive mail",
		Long: `Check whether email addresses can receive mail. Each address costs credits.

Statuses: valid (the mailbox accepts mail), invalid (it doesn't, or the address is
malformed, disposable or risky), catchall (the domain accepts any address and this
mailbox couldn't be confirmed), unknown.`,
		Example: `  rocketreach email verify jamie@rocketreach.co
  rocketreach email verify a@x.com b@y.com -o json`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError("specify at least one email address")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			// Each address is charged as it's verified, so a failure part way
			// through still prints the results already paid for, then the error.
			var bodies [][]byte
			var verifyErr error
			for i, email := range args {
				e := email
				body, _, err := readResponse(c.CreateEmailVerify(cmd.Context(), rocketreach.EmailVerifyInput{Email: &e})) //nolint:bodyclose // readResponse closes it
				if err != nil {
					verifyErr = err
					if len(args) > 1 {
						verifyErr = fmt.Errorf("verify %s (address %d of %d; %d verified above): %w", email, i+1, len(args), len(bodies), err)
					}
					break
				}
				bodies = append(bodies, body)
			}
			if len(bodies) == 0 {
				return verifyErr
			}
			// One address prints its object; several print a JSON array, even
			// when only some of them were verified.
			raw := bodies[0]
			if len(args) > 1 {
				raw = append(append([]byte("["), bytes.Join(bodies, []byte(","))...), ']')
			}
			err = a.render(raw, func(w io.Writer) error {
				var rows [][]string
				for _, b := range bodies {
					var v struct {
						Email          flex `json:"email"`
						Status         flex `json:"status"`
						MxRecord       flex `json:"mx_record"`
						CreditsCharged flex `json:"credits_charged"`
					}
					if err := decodeJSON(b, &v); err != nil {
						return err
					}
					rows = append(rows, []string{v.Email.String(), v.Status.String(), v.MxRecord.String(), v.CreditsCharged.String()})
				}
				return output.Rows(w, []string{"EMAIL", "STATUS", "MX RECORD", "CREDITS"}, rows)
			})
			return errors.Join(err, verifyErr)
		},
	})
	return cmd
}
