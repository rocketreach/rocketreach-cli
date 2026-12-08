package cli

import (
	"encoding/json"
	"io"

	"github.com/rocketreach/rocketreach-cli/internal/output"
)

// Views of people and companies, for table output.

type emailView struct {
	Email     flex `json:"email"`
	Type      flex `json:"type"`
	Grade     flex `json:"grade"`
	SMTPValid flex `json:"smtp_valid"`
}

type phoneView struct {
	Number      flex `json:"number"`
	Type        flex `json:"type"`
	Validity    flex `json:"validity"`
	Recommended flex `json:"recommended"`
}

type companyView struct {
	ID           flex            `json:"id"`
	Name         flex            `json:"name"`
	Domain       flex            `json:"domain"`
	EmailDomain  flex            `json:"email_domain"`
	Industry     flex            `json:"industry"`
	IndustryStr  flex            `json:"industry_str"`
	NumEmployees flex            `json:"num_employees"`
	Revenue      flex            `json:"revenue"`
	YearFounded  flex            `json:"year_founded"`
	TickerSymbol flex            `json:"ticker_symbol"`
	Phone        flex            `json:"phone"`
	City         flex            `json:"city"`
	Region       flex            `json:"region"`
	CountryCode  flex            `json:"country_code"`
	Links        map[string]flex `json:"links"`
	RrProfileURL flex            `json:"rr_profile_url"`
	Address      *struct {
		City    flex `json:"city"`
		Region  flex `json:"region"`
		Country flex `json:"country"`
	} `json:"address"`
}

func (c companyView) location() string {
	if a := c.Address; a != nil {
		if s := joinNonEmpty(", ", a.City, a.Region, a.Country); s != "" {
			return s
		}
	}
	return joinNonEmpty(", ", c.City, c.Region, c.CountryCode)
}

type profileView struct {
	ID               flex         `json:"id"`
	Name             flex         `json:"name"`
	Status           flex         `json:"status"`
	CurrentTitle     flex         `json:"current_title"`
	CurrentEmployer  flex         `json:"current_employer"`
	Location         flex         `json:"location"`
	City             flex         `json:"city"`
	Region           flex         `json:"region"`
	CountryCode      flex         `json:"country_code"`
	LinkedinURL      flex         `json:"linkedin_url"`
	RecommendedEmail flex         `json:"recommended_email"`
	Emails           []emailView  `json:"emails"`
	Phones           []phoneView  `json:"phones"`
	Company          *companyView `json:"company"`
}

func (p profileView) location() string {
	if p.Location != "" {
		return string(p.Location)
	}
	return joinNonEmpty(", ", p.City, p.Region, p.CountryCode)
}

func printProfile(w io.Writer, p profileView) error {
	if err := output.KV(w, [][2]string{
		{"Name", p.Name.String()},
		{"ID", p.ID.String()},
		{"Status", p.Status.String()},
		{"Title", p.CurrentTitle.String()},
		{"Employer", p.CurrentEmployer.String()},
		{"Location", p.location()},
		{"LinkedIn", p.LinkedinURL.String()},
		{"Recommended email", p.RecommendedEmail.String()},
	}); err != nil {
		return err
	}
	if len(p.Emails) > 0 {
		output.Section(w, "Emails")
		var rows [][]string
		for _, e := range p.Emails {
			rows = append(rows, []string{e.Email.String(), e.Type.String(), e.Grade.String(), e.SMTPValid.String()})
		}
		if err := output.Rows(w, []string{"EMAIL", "TYPE", "GRADE", "SMTP"}, rows); err != nil {
			return err
		}
	}
	if len(p.Phones) > 0 {
		output.Section(w, "Phones")
		var rows [][]string
		for _, ph := range p.Phones {
			rec := ""
			if ph.Recommended == "true" {
				rec = "yes"
			}
			rows = append(rows, []string{ph.Number.String(), ph.Type.String(), ph.Validity.String(), rec})
		}
		if err := output.Rows(w, []string{"NUMBER", "TYPE", "VALIDITY", "RECOMMENDED"}, rows); err != nil {
			return err
		}
	}
	if p.Company != nil {
		output.Section(w, "Company")
		return printCompany(w, *p.Company)
	}
	return nil
}

func printCompany(w io.Writer, c companyView) error {
	return output.KV(w, [][2]string{
		{"Name", c.Name.String()},
		{"ID", c.ID.String()},
		{"Domain", firstNonEmpty(c.Domain, c.EmailDomain)},
		{"Industry", firstNonEmpty(c.Industry, c.IndustryStr)},
		{"Employees", c.NumEmployees.String()},
		{"Revenue", c.Revenue.String()},
		{"Founded", c.YearFounded.String()},
		{"Ticker", c.TickerSymbol.String()},
		{"Location", c.location()},
		{"Phone", c.Phone.String()},
		{"LinkedIn", c.Links["linkedin"].String()},
		{"RocketReach", c.RrProfileURL.String()},
	})
}

// printProfileRows prints one line per profile, for status and search results.
func printProfileRows(w io.Writer, items []json.RawMessage, withStatus bool) error {
	headers := []string{"ID", "NAME", "TITLE", "EMPLOYER", "LOCATION"}
	if withStatus {
		headers = []string{"ID", "STATUS", "NAME", "TITLE", "EMPLOYER", "EMAIL"}
	}
	var rows [][]string
	for _, raw := range items {
		var p profileView
		if err := decodeJSON(raw, &p); err != nil {
			return err
		}
		if withStatus {
			rows = append(rows, []string{p.ID.String(), p.Status.String(), p.Name.String(), p.CurrentTitle.String(), p.CurrentEmployer.String(), p.RecommendedEmail.String()})
		} else {
			rows = append(rows, []string{p.ID.String(), p.Name.String(), p.CurrentTitle.String(), p.CurrentEmployer.String(), p.location()})
		}
	}
	return output.Rows(w, headers, rows)
}

func printCompanyRows(w io.Writer, items []json.RawMessage) error {
	var rows [][]string
	for _, raw := range items {
		var c companyView
		if err := decodeJSON(raw, &c); err != nil {
			return err
		}
		rows = append(rows, []string{
			c.ID.String(), c.Name.String(), firstNonEmpty(c.Domain, c.EmailDomain),
			firstNonEmpty(c.Industry, c.IndustryStr), c.location(),
		})
	}
	return output.Rows(w, []string{"ID", "NAME", "DOMAIN", "INDUSTRY", "LOCATION"}, rows)
}
