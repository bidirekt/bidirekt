package breakreport

import (
	"maps"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

// ToRawLine writes a break no sentence fits, so it is never swallowed.
func ToRawLine(reported model.ReportBreak) Line {
	return Line{
		Text:   Phrase{Plain(string(reported.Reason) + ToRawDetails(reported.Details))},
		Breaks: []model.ReportBreak{reported},
	}
}

func ToRawDetails(details map[string]string) string {
	if len(details) == 0 {
		return ""
	}

	pairs := make([]string, 0, len(details))
	for _, key := range slices.Sorted(maps.Keys(details)) {
		pairs = append(pairs, key+": "+details[key])
	}

	return " (" + strings.Join(pairs, ", ") + ")"
}
