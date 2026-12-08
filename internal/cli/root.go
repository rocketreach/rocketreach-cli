// Package cli defines the rocketreach command tree on top of the
// github.com/rocketreach/rocketreach-go API client.
package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/build"
	"github.com/rocketreach/rocketreach-cli/internal/config"
	"github.com/rocketreach/rocketreach-cli/internal/output"
)

// app holds the global flags and the helpers every command shares. Commands
// take it in their constructor: newXCmd(a *app) *cobra.Command.
type app struct {
	version    string
	outputFlag string
	baseURL    string
	timeout    time.Duration

	out    io.Writer
	errOut io.Writer
}

// Execute runs the CLI with os.Args, prints any error and returns the process
// exit code.
func Execute() int {
	return run(os.Args[1:], os.Stdout, os.Stderr)
}

func run(args []string, out, errOut io.Writer) int {
	root := newRootCmd(build.Version(), out, errOut)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(errOut, "Error:", err)
		return exitCode(err)
	}
	return ExitOK
}

func newRootCmd(version string, out, errOut io.Writer) *cobra.Command {
	a := &app{version: version, out: out, errOut: errOut}

	root := &cobra.Command{
		Use:     "rocketreach",
		Short:   "Search, look up and enrich contacts with RocketReach",
		Version: version,
		// Errors print once, without the full usage text after them. run
		// prints the error itself so it can pick the exit code.
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(out)
	root.SetErr(errOut)
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		if _, err := output.Resolve(a.outputFlag, a.out); err != nil {
			return usageError("%v", err)
		}
		return nil
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &ExitError{Code: ExitUsage, Err: err}
	})

	pf := root.PersistentFlags()
	pf.StringVarP(&a.outputFlag, "output", "o", "auto", "output format: auto, json, table (auto = table on a terminal, json when piped)")
	pf.StringVar(&a.baseURL, "base-url", "", "API base URL (default $"+config.EnvBaseURL+", config file, or "+rocketreach.DefaultBaseURL+")")
	pf.DurationVar(&a.timeout, "http-timeout", rocketreach.DefaultTimeout, "timeout for each HTTP request")

	root.SetHelpCommand(newHelpCmd(root))
	root.AddCommand(
		newAuthCmd(a),
		newAccountCmd(a),
		newPersonCmd(a),
		newCompanyCmd(a),
		newEmailCmd(a),
		newUniversalCmd(a),
	)

	// Keep this last: it only covers commands already in the tree.
	enforceUsageExitCodes(root)
	return root
}

// enforceUsageExitCodes makes every command in the tree exit with ExitUsage
// on bad arguments, so a new command gets the right exit codes without
// remembering to:
//
//   - A group (a command with subcommands and no Run) fails on any word that
//     isn't one of its subcommands, and prints its help when run bare. Left
//     alone, Cobra prints the help for `rocketreach person typo` and exits 0.
//   - A command's Args validator returns an *ExitError with ExitUsage. Cobra's
//     validators return plain errors, which would exit 1.
//   - A command without an Args validator accepts no arguments. Cobra's
//     default accepts anything.
//
// It also adds Cobra's `completion` command first so that it's covered too.
func enforceUsageExitCodes(root *cobra.Command) {
	root.InitDefaultCompletionCmd()
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, c := range cmd.Commands() {
			walk(c)
		}
		switch {
		case cmd.HasSubCommands() && !cmd.Runnable():
			cmd.Args = unknownSubcommand
			cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
		case cmd.Args == nil:
			cmd.Args = cobra.NoArgs
		}
		validate := cmd.Args
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			err := validate(cmd, args)
			if err == nil {
				return nil
			}
			if _, ok := errors.AsType[*ExitError](err); ok {
				return err
			}
			return &ExitError{Code: ExitUsage, Err: err}
		}
	}
	walk(root)
}

// unknownSubcommand is the Args validator for a group: any argument is a
// subcommand that doesn't exist. The message matches Cobra's own.
func unknownSubcommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2 // Cobra's default for its own suggestions
	}
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(suggestions, "\n\t")
	}
	return errors.New(msg)
}

// newHelpCmd replaces Cobra's default help command so `rocketreach help typo`
// fails instead of printing the root help and exiting 0.
func newHelpCmd(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Args:  cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			target, rest, err := root.Find(args)
			if err != nil {
				return &ExitError{Code: ExitUsage, Err: err}
			}
			if len(rest) > 0 {
				return usageError("unknown help topic %q", strings.Join(args, " "))
			}
			// Same setup Cobra's default help command does, so the output
			// matches --help.
			target.InitDefaultHelpFlag()
			target.InitDefaultVersionFlag()
			return target.Help()
		},
	}
}

// client returns an API client authenticated with the configured key (see
// config.ResolveAPIKey). It fails with ExitAuth when no key is set.
func (a *app) client() (*rocketreach.Client, error) {
	key, _, err := config.ResolveAPIKey()
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, &ExitError{Code: ExitAuth, Err: errors.New("no API key found: run `rocketreach auth login` or set " + config.EnvAPIKey)}
	}
	return a.clientWithKey(key)
}

// clientWithKey returns an API client for key, using the global flags for the
// base URL and timeout. The client retries HTTP 429 and drops null fields
// from request bodies (see rocketreach.New).
func (a *app) clientWithKey(key string) (*rocketreach.Client, error) {
	return rocketreach.New(key,
		rocketreach.WithBaseURL(config.ResolveBaseURL(a.baseURL)),
		rocketreach.WithUserAgent("rocketreach-cli/"+a.version),
		// Replacing the HTTP client drops New's default, so keep its retries.
		rocketreach.WithHTTPClient(&http.Client{
			Timeout:   a.timeout,
			Transport: rocketreach.NewRetryTransport(nil, rocketreach.DefaultMaxRetries),
		}),
	)
}

// render prints a raw API response as indented JSON, or calls table for the
// table format. Printing the raw body keeps fields the generated types don't
// know about. A nil table always prints JSON.
func (a *app) render(raw []byte, table func(w io.Writer) error) error {
	f, err := output.Resolve(a.outputFlag, a.out)
	if err != nil {
		return usageError("%v", err)
	}
	if f == output.Table && table != nil {
		return table(a.out)
	}
	return output.PrintJSON(a.out, raw)
}
