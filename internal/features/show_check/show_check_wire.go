package show_check

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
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
	Report         breakreport.Report
	Counterparts   []CounterpartRow
	DrawnSections  []string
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
		ParticipantURL: participantURL(check.ParticipantName),
		VersionURL:     versionURL(check.ParticipantName, check.Version),
		EnvironmentURL: "/environments/" + strconv.FormatInt(check.EnvironmentID, 10),
		Report:         report,
	}
	drawn := map[string]bool{}
	for _, counterpart := range report.Counterparts {
		page.Counterparts = append(page.Counterparts, toCounterpartRow(counterpart, output.CounterpartURLs))
		for _, protocol := range counterpart.Protocols {
			drawn[protocol.ReportKey] = true
		}
	}
	page.DrawnSections = slices.Sorted(maps.Keys(drawn))

	return page
}

func toCounterpartRow(counterpart breakreport.Counterpart, counterpartURLs map[string]string) CounterpartRow {
	row := CounterpartRow{Counterpart: counterpart}
	if !counterpart.Registered {
		row.URL = counterpartURLs[counterpart.Name]
		return row
	}

	row.URL = participantURL(counterpart.Name)
	row.VersionURL = versionURL(counterpart.Name, counterpart.Version)

	return row
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

func versionURL(participantName, version string) string {
	if version == "" || version == "." || version == ".." {
		return ""
	}

	return participantURL(participantName) + "/versions/" + url.PathEscape(version)
}

const (
	CheckShownMessage    = "check shown"
	InvalidIDMessage     = "invalid id"
	CheckNotFoundMessage = "check not found"
)

type ShowCheckResponseBody struct {
	Message string          `json:"message"`
	Check   CheckBody       `json:"check"`
	Report  ReportBody      `json:"report"`
	Results json.RawMessage `json:"results"`
}

type CheckBody struct {
	ID          int64           `json:"id"`
	Participant string          `json:"participant"`
	Version     string          `json:"version"`
	Environment EnvironmentBody `json:"environment"`
	Deployable  bool            `json:"deployable"`
	CreatedAt   time.Time       `json:"createdAt"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ReportBody struct {
	Stored       bool              `json:"stored"`
	Breaks       int               `json:"breaks"`
	Counterparts []CounterpartBody `json:"counterparts"`
}

type CounterpartBody struct {
	Name       string                `json:"name"`
	Role       model.CounterpartRole `json:"role"`
	Version    string                `json:"version"`
	Registered bool                  `json:"registered"`
	Deployable bool                  `json:"deployable"`
	Breaks     int                   `json:"breaks"`
	Graph      string                `json:"graph,omitempty"`
}

func toShowCheckResponseBody(output ShowCheckOutput) ShowCheckResponseBody {
	check := output.Check
	body := ShowCheckResponseBody{
		Message: CheckShownMessage,
		Check: CheckBody{
			ID:          check.ID,
			Participant: check.ParticipantName,
			Version:     check.Version,
			Environment: EnvironmentBody{ID: check.EnvironmentID, Name: check.EnvironmentName},
			Deployable:  check.Deployable,
			CreatedAt:   check.CreatedAt,
		},
		Report: ReportBody{
			Stored:       output.Report.Stored,
			Breaks:       output.Report.Breaks,
			Counterparts: make([]CounterpartBody, 0, len(output.Report.Counterparts)),
		},
		Results: check.Report,
	}
	for _, counterpart := range output.Report.Counterparts {
		body.Report.Counterparts = append(body.Report.Counterparts, CounterpartBody{
			Name:       counterpart.Name,
			Role:       counterpart.Role,
			Version:    counterpart.Version,
			Registered: counterpart.Registered,
			Deployable: counterpart.Deployable,
			Breaks:     counterpart.Breaks,
			Graph:      graphOf(counterpart.Name, output.CounterpartURLs),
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
