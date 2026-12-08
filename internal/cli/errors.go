package cli

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/rocketreach/rocketreach-go"
)

// Exit codes. Scripts and agents rely on these, so treat them as part of the
// public interface and document any change in the README.
const (
	ExitOK          = 0
	ExitGeneric     = 1
	ExitUsage       = 2
	ExitAuth        = 3
	ExitNotFound    = 4
	ExitRateLimited = 5
	ExitNoCredits   = 6
)

// ExitError carries a process exit code alongside an error.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

func exitCode(err error) int {
	if ee, ok := errors.AsType[*ExitError](err); ok {
		return ee.Code
	}
	return ExitGeneric
}

func usageError(format string, args ...any) error {
	return &ExitError{Code: ExitUsage, Err: fmt.Errorf(format, args...)}
}

// readResponse reads a raw client response with rocketreach.ReadResponse and
// gives a non-2xx status its exit code. Commands call the raw client methods
// rather than the *WithResponse ones, so the body is the API's JSON even when
// the live API drifts from the spec:
//
//	body, _, err := readResponse(c.GetAccount(ctx))
func readResponse(resp *http.Response, err error) ([]byte, http.Header, error) {
	body, header, err := rocketreach.ReadResponse(resp, err)
	if apiErr, ok := errors.AsType[*rocketreach.APIError](err); ok {
		return nil, nil, &ExitError{Code: statusExitCode(apiErr.StatusCode), Err: err}
	}
	return body, header, err
}

func statusExitCode(status int) int {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ExitAuth
	case http.StatusNotFound:
		return ExitNotFound
	case http.StatusTooManyRequests:
		return ExitRateLimited
	case http.StatusPaymentRequired:
		return ExitNoCredits
	}
	return ExitGeneric
}
