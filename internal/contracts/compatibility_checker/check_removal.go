package compatibility_checker

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
)

type RemovalReport struct {
	// Dependents has one entry per consumer version and environment that breaks: a participant can be in several.
	Dependents         []model.ParticipantDependent
	BrokenCompositions []BrokenComposition
}

// CheckRemoval answers who loses something it uses from the participant under a name other than its own.
func (this *CompatibilityChecker) CheckRemoval(
	ctx context.Context,
	participant *model.Participant,
	environments []model.Environment,
) RemovalReport {
	var report RemovalReport

	for _, hooks := range this.protocols {
		port, removes := hooks.(RemovalCounterparts)
		if !removes {
			continue
		}

		pairs := port.RemovalCounterparts(ctx, participant, environments)
		report.BrokenCompositions = append(report.BrokenCompositions, pairs.BrokenCompositions...)

		for _, pair := range pairs.Pairs {
			if len(this.checkExtraPair(pair.ExtraPair).LiveBreaks) == 0 {
				continue
			}

			dependent := model.ParticipantDependent{Name: pair.Counterpart.ParticipantName, NewestPublished: pair.NewestPublished}
			if pair.Running {
				dependent.Environments = []string{pair.Environment.Name}
			}

			report.Dependents = append(report.Dependents, dependent)
		}
	}

	return report
}
