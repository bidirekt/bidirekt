package compatibility_checker

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
)

type VerdictReader interface {
	GetVerdict(ctx context.Context, one, two int64) (*model.CompatibilityVerdict, bool)
}

type CompatibilityChecker struct {
	verdicts        VerdictReader
	protocols       []ProtocolHooks
	hooksByProtocol map[model.Protocol]ProtocolHooks
}

func NewCompatibilityChecker(verdicts VerdictReader, protocols []ProtocolHooks) *CompatibilityChecker {
	hooksByProtocol := make(map[model.Protocol]ProtocolHooks, len(protocols))
	for _, hooks := range protocols {
		hooksByProtocol[hooks.Protocol()] = hooks
	}

	return &CompatibilityChecker{verdicts: verdicts, protocols: protocols, hooksByProtocol: hooksByProtocol}
}

func (this *CompatibilityChecker) Check(
	ctx context.Context,
	contract *model.PersistedContract,
	environment *model.Environment,
	counterparts model.ResourceCounterparts,
) *ContractCompatibilityReport {
	report := NewContractCompatibilityReport(
		contract.ParticipantName,
		contract.Version,
		environment.Name,
		this.protocols,
	)

	pairs := &checkedPairs{
		verdicts:   this.verdicts,
		contractID: contract.ID,
		states:     make(map[[2]int64]*pairState),
	}

	assumed := this.checkExtraCounterparts(ctx, contract, environment, report)

	for _, resource := range contract.Resources {
		if resource.Removed {
			if resource.Direction == model.Provides {
				this.checkRemovedProvider(resource, contract.Resources, counterparts, report)
			}

			continue
		}

		switch resource.Direction {
		case model.Consumes:
			if assumed[resource.Protocol][resource.ConsumedProvider.String] {
				continue
			}

			this.checkConsumer(ctx, resource, counterparts, pairs, report)
		case model.Provides:
			this.checkProvider(ctx, resource, counterparts, pairs, report)
		}
	}

	return report
}

func (this *CompatibilityChecker) hooksOf(protocol model.Protocol) ProtocolHooks {
	hooks, registered := this.hooksByProtocol[protocol]
	if !registered {
		panic(fmt.Errorf("protocol %q has no checker hooks", protocol))
	}

	return hooks
}

// checkedPairs is the per-call memoization state: one entry per canonical snapshot pair,
// resolved on the pair's first occurrence. Snapshots are immutable, so nothing outlives the
// call and there is nothing to invalidate.
type checkedPairs struct {
	verdicts   VerdictReader
	contractID int64
	states     map[[2]int64]*pairState
}

type pairState struct {
	verdict  *model.CompatibilityVerdict
	injected bool
}

func (this *checkedPairs) resolve(ctx context.Context, counterpartContractID int64) *pairState {
	one, two := model.OrderContractPair(this.contractID, counterpartContractID)

	state, seen := this.states[[2]int64{one, two}]
	if seen {
		return state
	}

	state = &pairState{}
	if verdict, found := this.verdicts.GetVerdict(ctx, one, two); found {
		state.verdict = verdict
	}

	this.states[[2]int64{one, two}] = state

	return state
}

func (this *pairState) hit() bool {
	return this.verdict != nil
}

// replay injects the stored breaks once per pair: a verdict already aggregates every resource
// of the pair, so the remaining resources contribute nothing.
func (this *pairState) replay(item *CounterpartResult) {
	if this.injected {
		return
	}

	this.injected = true

	for _, verdictBreak := range this.verdict.Breaks {
		item.AppendCachedBreakChange(verdictBreak)
	}
}
