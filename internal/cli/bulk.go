package cli

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"
)

const maxBulkQueries = 100

// newBulkLookupCmd builds `person bulk-lookup`, or with universal set,
// `universal person bulk-lookup`, whose queries also take reveal_* columns.
func newBulkLookupCmd(a *app, universal bool) *cobra.Command {
	var file, profileList string
	var webhookID int
	var w waitFlags

	queryType := reflect.TypeFor[rocketreach.ProfileMatch]()
	statusCmd := "rocketreach person status"
	example := `  rocketreach person bulk-lookup --file people.csv --wait
  printf 'email\na@x.com\nb@y.com\n' | rocketreach person bulk-lookup --file -`
	if universal {
		queryType = reflect.TypeFor[rocketreach.UniversalCreditPersonLookupInput]()
		statusCmd = "rocketreach universal person status"
		example = `  rocketreach universal person bulk-lookup --file people.csv --wait`
	}

	cmd := &cobra.Command{
		Use:   "bulk-lookup",
		Short: "Look up as many as 100 people in one request",
		Long: `Look up as many as 100 people in one request.

--file takes a CSV file with a header row, or a JSON array of query objects ("-" reads
stdin). Each row or object needs enough to identify one person, like a single lookup.
Columns and keys:

` + wrapList(settableFields(queryType), "  ", 88) + `

Results arrive asynchronously. Pass --wait to poll for them, use --webhook-id, or check
later with ` + "`" + statusCmd + " --request-id <id>`.",
		Example: example,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if file == "" {
				return usageError("--file is required")
			}
			var pl *string
			if profileList != "" {
				pl = &profileList
			}
			var wh *int
			if cmd.Flags().Changed("webhook-id") {
				wh = &webhookID
			}

			// Read the queries before creating the client, so input errors don't need an API key.
			var send func(*rocketreach.Client) (*http.Response, error)
			if universal {
				queries, err := loadQueries[rocketreach.UniversalCreditPersonLookupInput](file, cmd.InOrStdin())
				if err != nil {
					return err
				}
				send = func(c *rocketreach.Client) (*http.Response, error) {
					return c.CreateUniversalPersonBulkLookup(cmd.Context(), rocketreach.UniversalCreditAPIBulkLookupQuery{Queries: &queries, ProfileList: pl, WebhookId: wh})
				}
			} else {
				queries, err := loadQueries[rocketreach.ProfileMatch](file, cmd.InOrStdin())
				if err != nil {
					return err
				}
				send = func(c *rocketreach.Client) (*http.Response, error) {
					return c.CreatePersonBulkLookup(cmd.Context(), rocketreach.APIBulkLookupQuery{Queries: &queries, ProfileList: pl, WebhookId: wh})
				}
			}

			c, err := a.client()
			if err != nil {
				return err
			}
			_, hdr, err := readResponse(send(c)) //nolint:bodyclose // readResponse closes it
			if err != nil {
				return err
			}
			status := legacyStatus(c)
			if universal {
				status = universalStatus(c)
			}
			return a.finishBulkLookup(cmd, hdr.Get("RR-Request-ID"), statusCmd, status, w)
		},
	}
	fl := cmd.Flags()
	fl.StringVarP(&file, "file", "f", "", "CSV or JSON file of queries (- for stdin)")
	fl.StringVar(&profileList, "profile-list", "", "add the results to this profile list")
	fl.IntVar(&webhookID, "webhook-id", 0, "webhook to notify when the lookups complete")
	w.register(cmd, 10*time.Minute)
	return cmd
}

// finishBulkLookup prints the queued request ID, or with --wait polls until
// every lookup in the request completes and prints the results. The lookups
// keep running server-side whatever happens here, so with --wait the request
// ID goes to stderr up front (the process may be killed mid-wait) and into any
// error, so the results can still be fetched later.
func (a *app) finishBulkLookup(cmd *cobra.Command, requestID, statusCmd string, status statusFunc, w waitFlags) error {
	if requestID == "" {
		return errors.New("bulk lookup accepted, but the response had no RR-Request-ID header")
	}
	if !w.wait {
		out, _ := json.Marshal(map[string]string{"request_id": requestID})
		return a.render(out, func(w io.Writer) error {
			_, err := fmt.Fprintf(w, "Bulk lookup queued.\nRequest ID: %s\nCheck progress: %s --request-id %s\n", requestID, statusCmd, requestID)
			return err
		})
	}
	fmt.Fprintf(a.errOut, "Bulk lookup queued. Request ID: %s\n", requestID)
	body, err := a.pollStatus(cmd.Context(), status, requestID, nil, w)
	if err == nil {
		err = a.renderProfileList(body)
	}
	if err != nil {
		return fmt.Errorf("%w\nRequest ID: %s. Get the results with: %s --request-id %s", err, requestID, statusCmd, requestID)
	}
	return nil
}

// loadQueries reads bulk lookup queries from a CSV file with a header row or
// a JSON array, into the generated query type T.
func loadQueries[T any](path string, stdin io.Reader) ([]T, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, usageError("read --file: %v", err)
	}

	var out []T
	if t := bytes.TrimSpace(data); len(t) > 0 && t[0] == '[' {
		dec := json.NewDecoder(bytes.NewReader(t))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&out); err != nil {
			return nil, usageError("parse JSON in --file: %v", err)
		}
	} else {
		r := csv.NewReader(bytes.NewReader(data))
		r.TrimLeadingSpace = true
		records, err := r.ReadAll()
		if err != nil {
			return nil, usageError("parse CSV in --file: %v", err)
		}
		if len(records) < 2 {
			return nil, usageError("CSV in --file needs a header row and at least one data row")
		}
		header := records[0]
		for i, rec := range records[1:] {
			var q T
			for j, col := range header {
				col = strings.ToLower(strings.TrimSpace(col))
				v := strings.TrimSpace(rec[j])
				if v == "" {
					continue
				}
				if err := setByJSONName(&q, col, []string{v}); err != nil {
					return nil, usageError("--file row %d: %v", i+2, err)
				}
			}
			out = append(out, q)
		}
	}
	if len(out) == 0 || len(out) > maxBulkQueries {
		return nil, usageError("--file must contain 1 to %d queries, found %d", maxBulkQueries, len(out))
	}
	return out, nil
}
