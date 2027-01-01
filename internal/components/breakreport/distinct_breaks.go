package breakreport

import (
	"maps"
	"slices"

	"github.com/bidirekt/bidirekt/internal/model"
)

// AppendDistinct keeps one entry of a break that is drawn once but was reported more than once.
func AppendDistinct(breaks []model.ReportBreak, reported model.ReportBreak) []model.ReportBreak {
	if slices.ContainsFunc(breaks, func(kept model.ReportBreak) bool {
		return kept.Reason == reported.Reason && kept.Role == reported.Role && maps.Equal(kept.Details, reported.Details)
	}) {
		return breaks
	}

	return append(breaks, reported)
}
