package compatibility_checker

import (
	"context"
	"maps"

	"github.com/bidirekt/bidirekt/internal/model"
)

// checkExtraCounterparts runs outside the pair cache: an extra counterpart has no contract of its own, so its
// breaks are always live. It answers the providers each protocol took over.
func (this *CompatibilityChecker) checkExtraCounterparts(
	ctx context.Context,
	contract *model.PersistedContract,
	environment *model.Environment,
	report *ContractCompatibilityReport,
) map[model.Protocol]map[string]bool {
	assumed := map[model.Protocol]map[string]bool{}

	for _, hooks := range this.protocols {
		port, extra := hooks.(ExtraCounterparts)
		if !extra {
			continue
		}

		pairs := port.ExtraCounterparts(ctx, contract, environment)
		assumed[hooks.Protocol()] = pairs.Providers

		for _, pair := range pairs.Pairs {
			report.AppendResult(pair.Counterpart.ParticipantName, this.checkExtraPair(pair))
		}
	}

	return assumed
}

func (this *CompatibilityChecker) checkExtraPair(pair ExtraPair) *CounterpartResult {
	result := NewCounterpartResult()
	result.Counterpart = pair.Counterpart
	role := sideUnderCheck(pair.Counterpart.Role)

	for index := range pair.Resources {
		for _, breakingChange := range this.compareExtra(&pair.Resources[index], pair, role) {
			breakingChange.Role = role
			breakingChange.Details = withDetails(breakingChange.Details, pair.Details)
			result.AppendLiveBreak(breakingChange)
		}
	}

	return result
}

// A consumed resource the provider lacks is not found when the consumer is under check, and removed when the
// provider is, unless its base never had it.
func (this *CompatibilityChecker) compareExtra(consumed *model.PersistedResource, pair ExtraPair, role model.BreakRole) []ContractBreakingChange {
	if pair.Contract == nil {
		return []ContractBreakingChange{{CheckedResource: consumed, Reason: pair.ReadyBreak.Reason, Details: pair.ReadyBreak.Details}}
	}

	provided, found := pair.Contract.Resources[consumed.ProviderHash]
	base := baseResource(pair.Base, consumed.ProviderHash)

	switch {
	case !found && role == model.RoleConsumer:
		return []ContractBreakingChange{this.toProviderResourceNotFound(consumed, nil)}
	case !found && pair.Base != nil && base == nil:
		return nil
	case !found:
		return []ContractBreakingChange{{CheckedResource: consumed, Reason: model.ReasonProviderResourceRemovedButStillConsumed}}
	case role == model.RoleConsumer:
		return this.checkResources(consumed, &provided)
	default:
		return this.checkResourcesSince(&provided, consumed, base)
	}
}

func baseResource(base *model.PersistedContract, providerHash string) *model.PersistedResource {
	if base == nil {
		return nil
	}

	resource, found := base.Resources[providerHash]
	if !found {
		return nil
	}

	return &resource
}

func withDetails(details, added map[string]string) map[string]string {
	if len(added) == 0 {
		return details
	}

	merged := maps.Clone(details)
	if merged == nil {
		merged = map[string]string{}
	}

	maps.Copy(merged, added)

	return merged
}

func sideUnderCheck(counterpartRole model.CounterpartRole) model.BreakRole {
	if counterpartRole == model.CounterpartProvider {
		return model.RoleConsumer
	}

	return model.RoleProvider
}
