package violation

import "github.com/bidirekt/bidirekt/internal/model"

func FromRefusal(refusal model.Refusal) Violation {
	return Violation{ErrorCode: refusal.Code, Path: refusal.Path, Source: refusal.Source, Details: refusal.Details}
}
