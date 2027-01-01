package breakreport

import (
	"encoding/json"

	"github.com/bidirekt/bidirekt/internal/model"
)

type ProtocolSection interface {
	Protocol() model.Protocol
	ReportKey() string
	ToSection(checked CheckedCounterpart, tree json.RawMessage) (Section, error)
}

// Section is what a counterpart breaks in one protocol, in the order it is shown.
type Section struct {
	Resources []Resource
	Fields    []FieldBreak
}

type CheckedCounterpart struct {
	Participant string
	Environment string
	Counterpart string
	IsGraph     bool
}

func (this CheckedCounterpart) ToConsumerAndProvider(role model.BreakRole) (consumer, provider string) {
	if role == model.RoleConsumer {
		return this.Participant, this.Counterpart
	}

	return this.Counterpart, this.Participant
}

func (this CheckedCounterpart) ToFixes(checkedAction, counterpartAction string) []Fix {
	return []Fix{
		{Participant: this.Participant, BeingDeployed: true, Action: checkedAction},
		{Participant: this.Counterpart, Action: counterpartAction},
	}
}
