package show_check

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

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
	ComparedWith   string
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
	names := make([]string, 0, len(report.Counterparts))
	for _, counterpart := range report.Counterparts {
		page.Counterparts = append(page.Counterparts, toCounterpartRow(counterpart, output.CounterpartURLs))
		names = append(names, counterpart.Name)
		for _, protocol := range counterpart.Protocols {
			drawn[protocol.ReportKey] = true
		}
	}
	page.ComparedWith = strings.Join(names, ", ")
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
