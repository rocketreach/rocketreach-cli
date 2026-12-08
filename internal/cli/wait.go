package cli

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

// pendingStatuses are lookup statuses that --wait keeps polling on. Anything
// else is terminal. Bulk lookups report "pending" for rows that haven't
// started, which the spec doesn't list.
var pendingStatuses = map[flex]bool{"pending": true, "progress": true, "searching": true, "waiting": true}

// waitFlags are the --wait flags of commands that start asynchronous lookups.
type waitFlags struct {
	wait                      bool
	waitTimeout, pollInterval time.Duration
}

func (w *waitFlags) register(cmd *cobra.Command, defaultTimeout time.Duration) {
	fl := cmd.Flags()
	fl.BoolVar(&w.wait, "wait", false, "poll until the lookup completes")
	fl.DurationVar(&w.waitTimeout, "wait-timeout", defaultTimeout, "give up waiting after this long")
	fl.DurationVar(&w.pollInterval, "poll-interval", 2*time.Second, "time between status checks while waiting")
}

// statusFunc calls a check-status endpoint for a request ID or profile IDs.
type statusFunc func(ctx context.Context, requestID string, ids []int) (*http.Response, error)

// pollStatus re-checks a lookup until every profile in it has left a pending
// status, and returns the final status body (a JSON array).
func (a *app) pollStatus(ctx context.Context, status statusFunc, requestID string, ids []int, w waitFlags) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, w.waitTimeout)
	defer cancel()
	a.progress("Waiting for lookup to complete…")

	for {
		if !sleepCtx(w.pollInterval, ctx.Done()) {
			return nil, fmt.Errorf("lookup did not complete within %s; check later with the status command", w.waitTimeout)
		}
		body, _, err := readResponse(status(ctx, requestID, ids)) //nolint:bodyclose // readResponse closes it
		if err != nil {
			if ctx.Err() != nil {
				continue // the next loop iteration reports the timeout
			}
			return nil, err
		}
		var items []struct {
			Status flex `json:"status"`
		}
		if err := decodeJSON(body, &items); err != nil {
			return nil, err
		}
		done := len(items) > 0
		for _, it := range items {
			if pendingStatuses[it.Status] {
				done = false
			}
		}
		if done {
			return body, nil
		}
	}
}

// sleepCtx waits for d, returning false if done closes first.
func sleepCtx(d time.Duration, done <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-done:
		return false
	}
}

// progress writes a status line to stderr, only when stderr is a terminal.
func (a *app) progress(format string, args ...any) {
	if output.IsTerminal(a.errOut) {
		fmt.Fprintf(a.errOut, format+"\n", args...)
	}
}
