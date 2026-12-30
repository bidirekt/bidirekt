package participant_usage

import (
	"context"
	"maps"
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/model"
)

type DependentsReader interface {
	ListDependents(ctx context.Context, participant *model.Participant) []model.ParticipantDependent
}

type ParticipantUsage struct {
	dependents           DependentsReader
	compatibilityChecker *compatibility_checker.CompatibilityChecker
}

func NewParticipantUsage(dependents DependentsReader, compatibilityChecker *compatibility_checker.CompatibilityChecker) *ParticipantUsage {
	return &ParticipantUsage{dependents: dependents, compatibilityChecker: compatibilityChecker}
}

type Usage struct {
	Dependents   []model.ParticipantDependent
	BrokenGraphs []model.BrokenGraph
	// LostGraphs are why a consumer of theirs is among the dependents, whatever it uses.
	LostGraphs []model.LostGraph
}

func (this Usage) InUse() bool {
	return len(this.Dependents) > 0 || len(this.BrokenGraphs) > 0
}

// Find answers who consumes the participant, by its own name or by a graph's, anywhere in the broker.
func (this *ParticipantUsage) Find(ctx context.Context, participant *model.Participant, environments []model.Environment) Usage {
	removal := this.compatibilityChecker.CheckRemoval(ctx, participant, environments)

	return Usage{
		Dependents: toDependents(
			slices.Concat(this.dependents.ListDependents(ctx, participant), removal.Dependents),
			environments,
		),
		LostGraphs: toLostGraphs(removal.LostCompositions),
	}
}

// FindInEnvironment answers which participants running in the environment consume the one that runs there, and which
// graphs need it to compose there.
func (this *ParticipantUsage) FindInEnvironment(ctx context.Context, participant *model.Participant, environment model.Environment) Usage {
	removal := this.compatibilityChecker.CheckRemovalFromEnvironment(ctx, participant, environment)
	dependents := toDependents(
		slices.Concat(this.dependents.ListDependents(ctx, participant), removal.Dependents),
		[]model.Environment{environment},
	)

	return Usage{
		Dependents: slices.DeleteFunc(dependents, func(dependent model.ParticipantDependent) bool {
			return len(dependent.Environments) == 0
		}),
		BrokenGraphs: toBrokenGraphs(removal.BrokenCompositions),
	}
}

func toBrokenGraphs(compositions []compatibility_checker.BrokenComposition) []model.BrokenGraph {
	graphs := make([]model.BrokenGraph, 0, len(compositions))
	for _, composition := range compositions {
		graphs = append(graphs, model.BrokenGraph(composition))
	}

	return graphs
}

func toLostGraphs(compositions []compatibility_checker.LostComposition) []model.LostGraph {
	graphs := make([]model.LostGraph, 0, len(compositions))
	for _, composition := range compositions {
		graphs = append(graphs, model.LostGraph(composition))
	}

	return graphs
}

// toDependents merges the entries of each participant into one, by name, its environments in the order given.
func toDependents(found []model.ParticipantDependent, environments []model.Environment) []model.ParticipantDependent {
	byName := map[string]model.ParticipantDependent{}

	for _, each := range found {
		dependent := byName[each.Name]
		dependent.Name = each.Name
		dependent.NewestPublished = dependent.NewestPublished || each.NewestPublished
		dependent.Environments = append(dependent.Environments, each.Environments...)
		byName[each.Name] = dependent
	}

	dependents := make([]model.ParticipantDependent, 0, len(byName))

	for _, name := range slices.Sorted(maps.Keys(byName)) {
		dependent := byName[name]
		runsIn := dependent.Environments
		dependent.Environments = nil

		for _, environment := range environments {
			if slices.Contains(runsIn, environment.Name) {
				dependent.Environments = append(dependent.Environments, environment.Name)
			}
		}

		dependents = append(dependents, dependent)
	}

	return dependents
}
