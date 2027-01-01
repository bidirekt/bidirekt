package breakreport

import "github.com/bidirekt/bidirekt/internal/model"

type BreakingBody struct {
	Breaks        []string `json:"breaks"`
	NeedsDeployed []string `json:"needsDeployed"`
	Text          Phrase   `json:"text"`
}

func ToBreakingBody(blocking model.BlockingCounterparts) BreakingBody {
	return BreakingBody{
		Breaks:        present(blocking.Breaks),
		NeedsDeployed: present(blocking.NeedsDeployed),
		Text:          ToBlockedSummary(blocking),
	}
}
