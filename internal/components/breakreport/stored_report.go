package breakreport

import (
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

type StoredReport struct {
	Report
	Stored bool
	// NotStored says why a blocked check shows no break, and is empty when it does.
	NotStored    Phrase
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
	Label         string
	Result        CounterpartResult
}

func (this *Reader) FromStoredCheck(check model.CompatibilityCheck, results []model.CompatibilityCheckResult) StoredReport {
	compared := make([]ComparedCounterpart, 0, len(results))
	for _, result := range results {
		compared = append(compared, ComparedCounterpart{Name: result.CounterpartName, Version: result.CounterpartVersion, Deployable: result.Deployable})
	}

	report := StoredReport{
		Report: this.ToReport(Check{
			Participant:  check.Participant.Name,
			Contract:     check.Version,
			Environment:  check.Environment.Name,
			Deployable:   check.Deployable,
			Tree:         check.Report,
			Counterparts: compared,
		}),
		Stored: check.Report != nil,
	}
	if !report.Stored && !check.Deployable {
		report.NotStored = Phrase{Plain("Why it broke wasn't stored for this check. Run can-i-deploy again to see it.")}
	}

	for _, result := range results {
		counterpart := Counterpart{
			Name:          result.CounterpartName,
			Version:       result.CounterpartVersion.String,
			Registered:    result.CounterpartParticipantID.Valid,
			ParticipantID: result.CounterpartParticipantID,
			CurrentName:   result.CounterpartCurrentName,
			Deployable:    result.Deployable,
			Result:        report.Results[result.CounterpartName],
		}
		if report.Stored {
			counterpart.Role = result.Role
		}
		counterpart.Breaks = counterpart.Result.Breaks()
		counterpart.Label = ToCounterpartLabel(counterpart.Deployable, counterpart.Breaks)

		report.Breaks += counterpart.Breaks
		report.Counterparts = append(report.Counterparts, counterpart)
	}
	slices.SortFunc(report.Counterparts, func(a, b Counterpart) int {
		return strings.Compare(a.Name, b.Name)
	})

	return report
}
