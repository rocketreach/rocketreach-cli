package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/rocketreach/rocketreach-cli/internal/config"
)

func newAuthCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage the stored API key",
	}
	cmd.AddCommand(newAuthLoginCmd(a), newAuthLogoutCmd(a), newAuthStatusCmd(a))
	return cmd
}

func newAuthLoginCmd(a *app) *cobra.Command {
	var withStdin, skipVerify, insecure bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Store an API key in the OS keychain",
		Long: `Store an API key in the OS keychain. If no keychain is available, or with
--insecure-storage, the key goes in the config file in plain text instead.

Find your key on the RocketReach API account page. In scripts, either pipe it in with
--with-stdin or skip login and set ` + config.EnvAPIKey + `.`,
		Example: `  rocketreach auth login
  echo "$KEY" | rocketreach auth login --with-stdin`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			key, err := readKey(cmd, withStdin)
			if err != nil {
				return err
			}
			if !skipVerify {
				if err := a.verifyKey(cmd.Context(), key); err != nil {
					return err
				}
			}
			src, err := config.StoreAPIKey(key, insecure)
			if err != nil {
				return fmt.Errorf("store API key: %w", err)
			}
			reportStored(a, src, insecure)
			return nil
		},
	}
	cmd.Flags().BoolVar(&withStdin, "with-stdin", false, "read the API key from stdin")
	cmd.Flags().BoolVar(&skipVerify, "skip-verify", false, "don't check the key against the API before saving")
	cmd.Flags().BoolVar(&insecure, "insecure-storage", false, "save the key in plain text in the config file instead of the OS keychain")
	return cmd
}

// reportStored says where a key was saved, and warns when it fell back to
// plain text because no keychain was available.
func reportStored(a *app, src config.Source, insecure bool) {
	where := string(src)
	if src == config.SourceFile {
		if p, err := config.Path(); err == nil {
			where += " (" + p + ")"
		}
	}
	fmt.Fprintf(a.errOut, "API key saved to %s.\n", where)
	if src == config.SourceFile && !insecure {
		fmt.Fprintln(a.errOut, "Warning: no OS keychain is available, so the key is stored in plain text.")
	}
}

func readKey(cmd *cobra.Command, withStdin bool) (string, error) {
	var key string
	switch {
	case withStdin:
		line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("read API key from stdin: %w", err)
		}
		key = line
	case term.IsTerminal(int(os.Stdin.Fd())):
		fmt.Fprint(cmd.ErrOrStderr(), "Paste your RocketReach API key: ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(cmd.ErrOrStderr())
		if err != nil {
			return "", err
		}
		key = string(b)
	default:
		return "", usageError("stdin is not a terminal; use --with-stdin to pipe the key in")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", usageError("empty API key")
	}
	return key, nil
}

func (a *app) verifyKey(ctx context.Context, key string) error {
	c, err := a.clientWithKey(key)
	if err != nil {
		return err
	}
	if _, _, err := readResponse(c.GetAccount(ctx)); err != nil { //nolint:bodyclose // readResponse closes it
		return fmt.Errorf("key verification failed: %w", err)
	}
	return nil
}

func newAuthLogoutCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the stored API key",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := config.DeleteAPIKey(); err != nil {
				return err
			}
			fmt.Fprintln(a.errOut, "Stored API key removed.")
			if os.Getenv(config.EnvAPIKey) != "" {
				fmt.Fprintf(a.errOut, "Note: %s is still set in your environment.\n", config.EnvAPIKey)
			}
			return nil
		},
	}
}

func newAuthStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which API key is in use and whether it works",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			key, src, err := config.ResolveAPIKey()
			if err != nil {
				return err
			}
			if key == "" {
				return &ExitError{Code: ExitAuth, Err: errors.New("not logged in: run `rocketreach auth login` or set " + config.EnvAPIKey)}
			}
			fmt.Fprintf(a.out, "Key:    %s\nSource: %s\nAPI:    %s\n", mask(key), src, config.ResolveBaseURL(a.baseURL))
			if err := a.verifyKey(cmd.Context(), key); err != nil {
				return err
			}
			fmt.Fprintln(a.out, "Status: valid")
			return nil
		},
	}
}

func mask(key string) string {
	if len(key) <= 8 {
		return strings.Repeat("*", len(key))
	}
	return key[:4] + strings.Repeat("*", len(key)-8) + key[len(key)-4:]
}
