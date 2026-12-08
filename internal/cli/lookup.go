package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/rocketreach/rocketreach-go"
	"github.com/spf13/cobra"
)

// lookupFlags are the person-identifying flags shared by every lookup endpoint.
type lookupFlags struct {
	email, linkedin, name, employer, phone, title string
	id, npi, webhookID                            int
	noCachedEmails                                bool
	waitFlags
}

func (f *lookupFlags) register(cmd *cobra.Command) {
	fl := cmd.Flags()
	fl.StringVar(&f.email, "email", "", "email address")
	fl.StringVar(&f.linkedin, "linkedin", "", "LinkedIn profile URL")
	fl.IntVar(&f.id, "id", 0, "RocketReach profile ID")
	fl.StringVar(&f.name, "name", "", "full name (requires --employer)")
	fl.StringVar(&f.employer, "employer", "", "current employer (requires --name)")
	fl.StringVar(&f.phone, "phone", "", "phone number (E.164 or international format)")
	fl.IntVar(&f.npi, "npi", 0, "NPI number (US healthcare professionals)")
	fl.StringVar(&f.title, "title", "", "job title, to help disambiguate")
	fl.IntVar(&f.webhookID, "webhook-id", 0, "webhook to notify when the lookup completes")
	fl.BoolVar(&f.noCachedEmails, "no-cached-emails", false, "leave emails empty until they are fully verified")
	f.waitFlags.register(cmd, 2*time.Minute)
}

const lookupLong = `Identify the person with one of --email, --linkedin, --id, --phone or --npi, or with
--name together with --employer.

Lookups run asynchronously: the first response may have status "progress" with partial
data. Pass --wait to poll until the lookup completes.`

// apply validates the flags and copies them into a generated params struct.
func (f *lookupFlags) apply(cmd *cobra.Command, params any) error {
	changed := cmd.Flags().Changed
	if (f.name != "") != (f.employer != "") {
		return usageError("--name and --employer must be used together")
	}
	if f.email == "" && f.linkedin == "" && !changed("id") && f.phone == "" && !changed("npi") && f.name == "" {
		return usageError("specify one of --email, --linkedin, --id, --phone, --npi, or --name with --employer")
	}
	var fields [][2]string
	add := func(cond bool, field, val string) {
		if cond {
			fields = append(fields, [2]string{field, val})
		}
	}
	add(f.email != "", "email", f.email)
	add(f.linkedin != "", "linkedin_url", f.linkedin)
	add(changed("id"), "id", strconv.Itoa(f.id))
	add(f.name != "", "name", f.name)
	add(f.employer != "", "current_employer", f.employer)
	add(f.phone != "", "phone", f.phone)
	add(changed("npi"), "npi_number", strconv.Itoa(f.npi))
	add(f.title != "", "title", f.title)
	add(changed("webhook-id"), "webhook_id", strconv.Itoa(f.webhookID))
	add(f.noCachedEmails, "return_cached_emails", "false")
	for _, kv := range fields {
		if err := setByJSONName(params, kv[0], []string{kv[1]}); err != nil {
			return err
		}
	}
	return nil
}

func legacyStatus(c *rocketreach.Client) statusFunc {
	return func(ctx context.Context, requestID string, ids []int) (*http.Response, error) {
		p := &rocketreach.CheckPersonLookupStatusParams{}
		if requestID != "" {
			p.RrRequestId = &requestID
		}
		if len(ids) > 0 {
			p.Ids = &ids
		}
		return c.CheckPersonLookupStatus(ctx, p)
	}
}

func universalStatus(c *rocketreach.Client) statusFunc {
	return func(ctx context.Context, requestID string, ids []int) (*http.Response, error) {
		p := &rocketreach.CheckUniversalPersonLookupStatusParams{}
		if requestID != "" {
			p.RrRequestId = &requestID
		}
		if len(ids) > 0 {
			p.Ids = &ids
		}
		return c.CheckUniversalPersonLookupStatus(ctx, p)
	}
}

// finishLookup handles --wait and output for a single-person lookup response.
func (a *app) finishLookup(ctx context.Context, body []byte, hdr http.Header, w waitFlags, status statusFunc) error {
	var p profileView
	if err := decodeJSON(body, &p); err != nil {
		return err
	}
	if w.wait && pendingStatuses[p.Status] {
		requestID := hdr.Get("RR-Request-ID")
		var ids []int
		if id, err := strconv.Atoi(p.ID.String()); err == nil {
			ids = []int{id}
		}
		if requestID == "" && ids == nil {
			return errors.New("cannot wait: response had neither an RR-Request-ID header nor a profile ID")
		}
		res, err := a.pollStatus(ctx, status, requestID, ids, w)
		if err != nil {
			return err
		}
		var items []json.RawMessage
		if err := decodeJSON(res, &items); err != nil {
			return err
		}
		// The status endpoints don't return the "company" object that
		// /profile-company/lookup adds, so carry it over.
		body = carryOverKey(body, items[0], "company")
		p = profileView{}
		if err := decodeJSON(body, &p); err != nil {
			return err
		}
	}
	if p.Status != "complete" {
		msg := fmt.Sprintf("lookup status is %q", p.Status)
		if pendingStatuses[p.Status] && !w.wait {
			msg += "; contact info may be incomplete (use --wait, or the status command)"
		}
		fmt.Fprintln(a.errOut, "Warning:", msg)
	}
	return a.render(body, func(w io.Writer) error { return printProfile(w, p) })
}

// carryOverKey returns dst with src's value for key added, if dst lacks it.
func carryOverKey(src, dst []byte, key string) []byte {
	var s, d map[string]json.RawMessage
	if json.Unmarshal(src, &s) != nil || json.Unmarshal(dst, &d) != nil {
		return dst
	}
	v, ok := s[key]
	if !ok || d[key] != nil {
		return dst
	}
	d[key] = v
	out, err := json.Marshal(d)
	if err != nil {
		return dst
	}
	return out
}

func newStatusCmd(a *app, statusFor func(*rocketreach.Client) statusFunc) *cobra.Command {
	var requestID string
	var ids []int
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Check the status of earlier lookups",
		Example: `  rocketreach person status --id 123456 --id 789012
  rocketreach person status --request-id 3f2b…`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if requestID == "" && len(ids) == 0 {
				return usageError("specify --request-id or at least one --id")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			body, _, err := readResponse(statusFor(c)(cmd.Context(), requestID, ids)) //nolint:bodyclose // readResponse closes it
			if err != nil {
				return err
			}
			return a.renderProfileList(body)
		},
	}
	cmd.Flags().StringVar(&requestID, "request-id", "", "RR-Request-ID from a lookup or bulk lookup")
	cmd.Flags().IntSliceVar(&ids, "id", nil, "profile ID (repeatable)")
	return cmd
}

func (a *app) renderProfileList(body []byte) error {
	return a.render(body, func(w io.Writer) error {
		var items []json.RawMessage
		if err := decodeJSON(body, &items); err != nil {
			return err
		}
		return printProfileRows(w, items, true)
	})
}
