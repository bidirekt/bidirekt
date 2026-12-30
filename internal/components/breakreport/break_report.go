package breakreport

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

type Report struct {
	Stored       bool
	Breaks       int
	Counterparts []Counterpart
}

type Counterpart struct {
	Name       string
	Role       model.CounterpartRole
	Version    string
	Registered bool
	// ParticipantID and CurrentName are who a registered counterpart is today.
	ParticipantID null.Int
	CurrentName   null.String
	Deployable    bool
	Breaks        int
	// only the sections it breaks in, ordered by ReportKey
	Protocols []ProtocolBreaks
}

type ProtocolBreaks struct {
	ReportKey string
	Template  string
	Display   any
}

type Fix struct {
	Participant string
	Action      string
	Checked     bool
	Link        *Link
}

type Link struct {
	Text string
	URL  string
}

type Reader struct {
	sections []ProtocolSection
}

func NewReader(sections []ProtocolSection) *Reader {
	return &Reader{sections: slices.SortedFunc(slices.Values(sections), func(a, b ProtocolSection) int {
		return strings.Compare(a.ReportKey(), b.ReportKey())
	})}
}

func (this *Reader) SectionFiles() []fs.FS {
	files := make([]fs.FS, 0, len(this.sections))
	for _, section := range this.sections {
		files = append(files, section.Files())
	}
	return files
}

func (this *Reader) FromStoredCheck(check model.CompatibilityCheck, results []model.CompatibilityCheckResult) Report {
	counterparts := make([]Counterpart, 0, len(results))
	for _, result := range results {
		counterpart := Counterpart{
			Name:          result.CounterpartName,
			Version:       result.CounterpartVersion.String,
			Registered:    result.CounterpartParticipantID.Valid,
			ParticipantID: result.CounterpartParticipantID,
			CurrentName:   result.CounterpartCurrentName,
			Deployable:    result.Deployable,
		}
		if check.Report != nil {
			counterpart.Role = result.Role
		}
		counterparts = append(counterparts, counterpart)
	}
	slices.SortFunc(counterparts, func(a, b Counterpart) int {
		return strings.Compare(a.Name, b.Name)
	})

	if check.Report == nil {
		return Report{Counterparts: counterparts}
	}

	var stored map[string]map[string]json.RawMessage
	if err := json.Unmarshal(check.Report, &stored); err != nil {
		panic(fmt.Errorf("error decoding stored check report: %w", err))
	}

	report := Report{Stored: true, Counterparts: make([]Counterpart, 0, len(counterparts))}
	for _, counterpart := range counterparts {
		checked := CheckedCounterpart{Participant: check.Participant.Name, Environment: check.Environment.Name, Counterpart: counterpart}
		for _, section := range this.sections {
			reported, err := section.ToSection(checked, stored[counterpart.Name][section.ReportKey()])
			if err != nil {
				panic(fmt.Errorf("error decoding the %s section of a stored check report: %w", section.Protocol(), err))
			}

			counterpart.Breaks += reported.Breaks
			if reported.Breaks > 0 {
				counterpart.Protocols = append(counterpart.Protocols, ProtocolBreaks{ReportKey: section.ReportKey(), Template: section.Template(), Display: reported.Display})
			}
		}

		report.Breaks += counterpart.Breaks
		report.Counterparts = append(report.Counterparts, counterpart)
	}

	return report
}
