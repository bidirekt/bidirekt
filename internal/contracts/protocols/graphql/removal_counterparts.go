package graphql

import (
	"context"
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
)

// RemovalCounterparts compares each consumer of the graph the participant's newest version declares with that graph
// without the participant. The graph is composed from the newest versions, since the participant may run nowhere.
func (this CheckerHooks) RemovalCounterparts(
	ctx context.Context,
	participant *model.Participant,
	environments []model.Environment,
) compatibility_checker.RemovalPairs {
	var removal compatibility_checker.RemovalPairs

	graph := this.graphs.NewestGraph(ctx, participant.ID)
	if graph == "" {
		return removal
	}

	consumers := this.removalConsumers(ctx, participant, graph, environments)
	if len(consumers) == 0 {
		return removal
	}

	members := this.loadMembers(ctx, this.graphs.NewestMembers(ctx, graph, participant.ID))
	base, without := toComposedGraph(graph, members), toComposedGraph(graph, membersBut(participant.ID, members))

	var toExtraPair func(consumer removalConsumer) compatibility_checker.ExtraPair

	switch {
	case len(without.members) == 0:
		removal.LostCompositions = []compatibility_checker.LostComposition{{Name: graph}}
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.brokenBy(without.notDeployed())
		}
	case without.contract == nil:
		removal.LostCompositions = []compatibility_checker.LostComposition{{Name: graph, Errors: without.failures}}
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.brokenBy(without.notComposable())
		}
	default:
		// When only the graph without the participant composes, the base has no contract and every break counts.
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.comparedWith(without, base)
		}
	}

	for _, consumer := range consumers {
		removal.Pairs = append(removal.Pairs, consumer.toPair(toExtraPair(consumer)))
	}

	return removal
}

// RemovalCounterpartsFromEnvironment compares each consumer of the graph deployed there with it without the participant.
func (this CheckerHooks) RemovalCounterpartsFromEnvironment(
	ctx context.Context,
	participant *model.Participant,
	environment model.Environment,
) compatibility_checker.RemovalPairs {
	graph := this.graphs.DeployedGraph(ctx, environment.ID, participant.ID)
	if graph == "" {
		return compatibility_checker.RemovalPairs{}
	}

	return this.removalFromDeployedGraph(ctx, participant, graph, environment)
}

// When the deployed graph does not compose, or has no other member, every consumer depends on the participant:
// comparing would drop the breaks the deployed graph already has.
func (this CheckerHooks) removalFromDeployedGraph(
	ctx context.Context,
	participant *model.Participant,
	graph string,
	environment model.Environment,
) compatibility_checker.RemovalPairs {
	var removal compatibility_checker.RemovalPairs

	graphs := newGraphsInCheck(this, participant.ID, nil, &environment)
	base, without := graphs.base(ctx, graph), graphs.withoutParticipant(ctx, graph)

	var toExtraPair func(consumer removalConsumer) compatibility_checker.ExtraPair

	switch {
	case base.contract == nil:
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.brokenBy(base.notComposable())
		}
	case len(without.members) == 0:
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.brokenBy(without.notDeployed())
		}
	case without.contract == nil:
		removal.BrokenCompositions = []compatibility_checker.BrokenComposition{{Name: graph, Environment: environment, Errors: without.failures}}
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.brokenBy(without.notComposable())
		}
	default:
		toExtraPair = func(consumer removalConsumer) compatibility_checker.ExtraPair {
			return consumer.comparedWith(without, base)
		}
	}

	for _, consumer := range this.removalConsumers(ctx, participant, graph, []model.Environment{environment}) {
		consumer.environment = environment
		removal.Pairs = append(removal.Pairs, consumer.toPair(toExtraPair(consumer)))
	}

	return removal
}

type removalConsumer struct {
	graphConsumer
	environment     model.Environment
	running         bool
	newestPublished bool
}

func (this removalConsumer) toPair(pair compatibility_checker.ExtraPair) compatibility_checker.RemovalPair {
	return compatibility_checker.RemovalPair{
		ExtraPair:       pair,
		Environment:     this.environment,
		Running:         this.running,
		NewestPublished: this.newestPublished,
	}
}

// removalConsumers are the versions of the other participants that consume the graph: those running in the
// environments, and the newest published ones that run in none of them.
func (this CheckerHooks) removalConsumers(
	ctx context.Context,
	participant *model.Participant,
	graph string,
	environments []model.Environment,
) []removalConsumer {
	var consumers []removalConsumer

	add := func(version graphqlmodel.GraphContract, consumer removalConsumer) {
		if version.ParticipantID == participant.ID {
			return
		}

		loaded, consumes := this.loadGraphConsumer(ctx, graph, version)
		if !consumes {
			return
		}

		consumer.graphConsumer = loaded
		consumers = append(consumers, consumer)
	}

	newest := this.graphs.NewestConsumers(ctx, graph)
	running := map[graphqlmodel.GraphContract]bool{}

	for _, environment := range environments {
		for _, version := range this.graphs.DeployedConsumers(ctx, environment.ID, graph) {
			running[version] = true
			add(version, removalConsumer{environment: environment, running: true, newestPublished: slices.Contains(newest, version)})
		}
	}

	for _, version := range newest {
		if !running[version] {
			add(version, removalConsumer{newestPublished: true})
		}
	}

	return consumers
}
