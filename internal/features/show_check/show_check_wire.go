package show_check

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	checkIDParam = "id"

	showCheckTemplate = "show_check.html"
)

type ShowCheckPage struct {
	Check          *model.CompatibilityCheck
	ParticipantURL string
	VersionURL     string
	EnvironmentURL string
	Label          string
	VerdictWords   string
	Report         breakreport.StoredReport
	Counterparts   []CounterpartRow
	Stylesheet     string
}

type CounterpartRow struct {
	breakreport.Counterpart
	URL        string
	VersionURL string
}

func newShowCheckPage(output ShowCheckOutput) ShowCheckPage {
	check, report := output.Check, output.Report
	page := ShowCheckPage{
		Check:          check,
		ParticipantURL: pages.HistoryParticipantURL(check.Participant),
		VersionURL:     pages.HistoryVersionURL(check.Participant, check.Version, check.PublicationID),
		EnvironmentURL: pages.HistoryEnvironmentURL(check.Environment),
		Label:          breakreport.ToCheckLabel(check.Deployable),
		VerdictWords:   breakreport.ToVerdictWords(check.Deployable),
		Report:         report,
		Stylesheet:     "/assets/" + breakreport.Stylesheet,
	}
	for _, counterpart := range report.Counterparts {
		page.Counterparts = append(page.Counterparts, toCounterpartRow(counterpart, output.CounterpartURLs))
	}

	return page
}

func toCounterpartRow(counterpart breakreport.Counterpart, counterpartURLs map[string]string) CounterpartRow {
	row := CounterpartRow{Counterpart: counterpart}
	if !counterpart.Registered {
		row.URL = counterpartURLs[counterpart.Name]
		return row
	}

	row.URL = pages.ParticipantURL(counterpart.CurrentName.String)
	row.VersionURL = pages.VersionURL(counterpart.CurrentName.String, counterpart.Version)

	return row
}

const (
	CheckShownMessage    = "check shown"
	InvalidIDMessage     = "invalid id"
	CheckNotFoundMessage = "check not found"
)

type ShowCheckResponseBody struct {
	Message  string                                   `json:"message"`
	Check    CheckBody                                `json:"check"`
	Verdict  breakreport.Phrase                       `json:"verdict"`
	Compared breakreport.Phrase                       `json:"compared"`
	Report   ReportBody                               `json:"report"`
	Results  map[string]breakreport.CounterpartResult `json:"results"`
}

type CheckBody struct {
	ID                 int64           `json:"id"`
	Participant        string          `json:"participant"`
	CurrentParticipant null.String     `json:"currentParticipant"`
	Version            string          `json:"version"`
	PublicationID      null.Int        `json:"publicationId"`
	Environment        EnvironmentBody `json:"environment"`
	Deployable         bool            `json:"deployable"`
	Label              string          `json:"label"`
	CreatedAt          time.Time       `json:"createdAt"`
}

type EnvironmentBody struct {
	ID   null.Int `json:"id"`
	Name string   `json:"name"`
}

type ReportBody struct {
	Stored       bool               `json:"stored"`
	NotStored    breakreport.Phrase `json:"notStored"`
	Breaks       int                `json:"breaks"`
	Counterparts []CounterpartBody  `json:"counterparts"`
}

type CounterpartBody struct {
	Name        string                `json:"name"`
	CurrentName null.String           `json:"currentName"`
	Role        model.CounterpartRole `json:"role"`
	Version     string                `json:"version"`
	Registered  bool                  `json:"registered"`
	Deployable  bool                  `json:"deployable"`
	Label       string                `json:"label"`
	Breaks      int                   `json:"breaks"`
	Graph       string                `json:"graph,omitempty"`
}

func toShowCheckResponseBody(output ShowCheckOutput) ShowCheckResponseBody {
	check := output.Check
	body := ShowCheckResponseBody{
		Message: CheckShownMessage,
		Check: CheckBody{
			ID:                 check.ID,
			Participant:        check.Participant.Name,
			CurrentParticipant: check.Participant.CurrentName,
			Version:            check.Version,
			PublicationID:      check.PublicationID,
			Environment:        EnvironmentBody{ID: check.Environment.ID, Name: check.Environment.Name},
			Deployable:         check.Deployable,
			Label:              breakreport.ToCheckLabel(check.Deployable),
			CreatedAt:          check.CreatedAt,
		},
		Verdict:  output.Report.Verdict,
		Compared: output.Report.Compared,
		Report: ReportBody{
			Stored:       output.Report.Stored,
			NotStored:    output.Report.NotStored,
			Breaks:       output.Report.Breaks,
			Counterparts: make([]CounterpartBody, 0, len(output.Report.Counterparts)),
		},
		Results: output.Report.Results,
	}
	for _, counterpart := range output.Report.Counterparts {
		body.Report.Counterparts = append(body.Report.Counterparts, CounterpartBody{
			Name:        counterpart.Name,
			CurrentName: counterpart.CurrentName,
			Role:        counterpart.Role,
			Version:     counterpart.Version,
			Registered:  counterpart.Registered,
			Deployable:  counterpart.Deployable,
			Label:       counterpart.Label,
			Breaks:      counterpart.Breaks,
			Graph:       graphOf(counterpart.Name, output.CounterpartURLs),
		})
	}

	return body
}

func graphOf(counterpartName string, counterpartURLs map[string]string) string {
	if _, found := counterpartURLs[counterpartName]; found {
		return counterpartName
	}

	return ""
}
