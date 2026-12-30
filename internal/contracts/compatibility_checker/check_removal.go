package compatibility_checker

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
)

type RemovalReport struct {
	// Dependents has one entry per consumer version and environment that breaks: a participant can be in several.
	Dependents         []model.ParticipantDependent
	BrokenCompositions []BrokenComposition
	LostCompositions   []LostComposition
}

// CheckRemoval answers who loses something it uses from the participant under a name other than its own.
func (this *CompatibilityChecker) CheckRemoval(
	ctx context.Context,
	participant *model.Participant,
	environments []model.Environment,
) RemovalReport {
	return this.checkRemoval(func(port RemovalCounterparts) RemovalPairs {
		return port.RemovalCounterparts(ctx, participant, environments)
	})
}

// CheckRemovalFromEnvironment answers as CheckRemoval, for a participant that leaves only that environment.
func (this *CompatibilityChecker) CheckRemovalFromEnvironment(
	ctx context.Context,
	participant *model.Participant,
	environment model.Environment,
) RemovalReport {
	return this.checkRemoval(func(port RemovalCounterparts) RemovalPairs {
		return port.RemovalCounterpartsFromEnvironment(ctx, participant, environment)
	})
}

func (this *CompatibilityChecker) checkRemoval(pairsOf func(port RemovalCounterparts) RemovalPairs) RemovalReport {
	var report RemovalReport

	for _, hooks := range this.protocols {
		port, removes := hooks.(RemovalCounterparts)
		if !removes {
			continue
		}

		pairs := pairsOf(port)
		report.BrokenCompositions = append(report.BrokenCompositions, pairs.BrokenCompositions...)
		report.LostCompositions = append(report.LostCompositions, pairs.LostCompositions...)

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
