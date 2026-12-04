package compatibility_checker

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
)

func (this *CompatibilityChecker) checkProvider(
	ctx context.Context,
	providerResource model.PersistedResource,
	counterparts model.ResourceCounterparts,
	pairs *checkedPairs,
	report *ContractCompatibilityReport,
) {
	consumers := counterparts.Consumers[providerResource.ProviderHash]

	for _, consumerResource := range consumers {
		result := NewCounterpartResult()
		result.Counterpart.ParticipantID = consumerResource.ParticipantID
		result.Counterpart.ContractID = consumerResource.ContractID
		result.Counterpart.ParticipantVersion = consumerResource.ParticipantVersion
		result.Counterpart.ParticipantName = consumerResource.ParticipantName
		result.Counterpart.Role = model.CounterpartConsumer

		pair := pairs.resolve(ctx, consumerResource.ContractID)

		if pair.hit() {
			result.VerdictCached = true
			pair.replay(result)
		} else {
			for _, breakingChange := range this.checkResources(&providerResource, &consumerResource) {
				result.AppendContractBreakChange(breakingChange)
			}
		}

		report.AppendResult(consumerResource.ParticipantName, result)
	}
}
