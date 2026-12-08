package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/config"
	"github.com/rocketreach/rocketreach-cli/internal/output"
)

func newAccountCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "account",
		Short: "Show account details and credit usage",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			body, _, err := readResponse(c.GetAccount(cmd.Context())) //nolint:bodyclose // readResponse closes it
			if err != nil {
				return err
			}
			return a.render(body, func(w io.Writer) error {
				var u struct {
					ID          flex `json:"id"`
					FirstName   flex `json:"first_name"`
					LastName    flex `json:"last_name"`
					Email       flex `json:"email"`
					State       flex `json:"state"`
					CreditUsage lenient[[]struct {
						CreditType flex `json:"credit_type"`
						Allocated  flex `json:"allocated"`
						Used       flex `json:"used"`
						Remaining  flex `json:"remaining"`
					}] `json:"credit_usage"`
				}
				if err := decodeJSON(body, &u); err != nil {
					return err
				}
				if err := output.KV(w, [][2]string{
					{"Name", joinNonEmpty(" ", u.FirstName, u.LastName)},
					{"Email", u.Email.String()},
					{"ID", u.ID.String()},
					{"State", u.State.String()},
				}); err != nil {
					return err
				}
				if len(u.CreditUsage.V) == 0 {
					return nil
				}
				output.Section(w, "Credits")
				var rows [][]string
				for _, cu := range u.CreditUsage.V {
					rows = append(rows, []string{cu.CreditType.String(), cu.Allocated.String(), cu.Used.String(), cu.Remaining.String()})
				}
				return output.Rows(w, []string{"TYPE", "ALLOCATED", "USED", "REMAINING"}, rows)
			})
		},
	}
	cmd.AddCommand(newAccountNewKeyCmd(a))
	return cmd
}

func newAccountNewKeyCmd(a *app) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "new-key",
		Short: "Generate a new API key",
		Long: `Generate a new API key for your account. Your current key may stop working.

If the current key came from the keychain or config file, the new key replaces it in the
same place.
If it came from ` + config.EnvAPIKey + `, update that variable yourself.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			key, src, err := config.ResolveAPIKey()
			if err != nil {
				return err
			}
			if key == "" {
				return &ExitError{Code: ExitAuth, Err: errors.New("no API key found: run `rocketreach auth login` or set " + config.EnvAPIKey)}
			}
			if !yes {
				if err := confirm(cmd, "Generate a new API key? Your current key may stop working. [y/N]: "); err != nil {
					return err
				}
			}
			c, err := a.clientWithKey(key)
			if err != nil {
				return err
			}
			body, _, err := readResponse(c.CreateNewApiKey(cmd.Context(), rocketreach.APIKey{ApiKey: &key})) //nolint:bodyclose // readResponse closes it
			if err != nil {
				return err
			}
			var out struct {
				APIKey string `json:"api_key"`
			}
			if err := decodeJSON(body, &out); err != nil {
				return err
			}
			if out.APIKey == "" {
				return errors.New("the API returned no new key")
			}
			switch src {
			case config.SourceKeyring, config.SourceFile:
				// Keep the new key where the old one was, so a plain-text key stays one.
				insecure := src == config.SourceFile
				stored, err := config.StoreAPIKey(out.APIKey, insecure)
				if err != nil {
					return fmt.Errorf("new key created but not saved (%w); it is: %s", err, out.APIKey)
				}
				reportStored(a, stored, insecure)
			case config.SourceEnv:
				fmt.Fprintf(a.errOut, "Update %s with the new key.\n", config.EnvAPIKey)
			}
			return a.render(body, func(w io.Writer) error {
				_, err := fmt.Fprintf(w, "New API key: %s\n", out.APIKey)
				return err
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}

// confirm asks a yes/no question on the terminal. Without a terminal it
// refuses, so scripts must pass --yes explicitly.
func confirm(cmd *cobra.Command, prompt string) error {
	if !output.IsTerminal(os.Stdin) {
		return usageError("confirmation required: pass --yes")
	}
	fmt.Fprint(cmd.ErrOrStderr(), prompt)
	line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
		return errors.New("aborted")
	}
	return nil
}
