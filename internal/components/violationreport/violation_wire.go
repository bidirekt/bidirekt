package violationreport

import (
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

type ViolationBody struct {
	Code    string             `json:"code"`
	Path    string             `json:"path"`
	Source  string             `json:"source"`
	Details map[string]any     `json:"details"`
	Text    breakreport.Phrase `json:"text"`
}

func (this *Reporter) ToViolationBodies(violations []violation.Violation) []ViolationBody {
	bodies := make([]ViolationBody, 0, len(violations))
	for _, refused := range violations {
		bodies = append(bodies, ViolationBody{
			Code:    refused.ErrorCode,
			Path:    refused.Path,
			Source:  refused.Source,
			Details: refused.Details,
			Text:    this.ToSentence(refused),
		})
	}

	return bodies
}
