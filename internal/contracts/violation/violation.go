package violation

import (
	"cmp"
	"slices"
	"strings"
)

type Violation struct {
	ErrorCode string         `json:"code"`
	Path      string         `json:"path"`
	Source    string         `json:"source"`
	Details   map[string]any `json:"details"`
}

func SortedBySource(violations []Violation) []Violation {
	sorted := slices.Clone(violations)

	slices.SortStableFunc(sorted, func(a, b Violation) int {
		return strings.Compare(a.Source, b.Source)
	})

	return sorted
}

func SortedByLocation(violations []Violation) []Violation {
	sorted := slices.Clone(violations)

	slices.SortStableFunc(sorted, func(a, b Violation) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Path, b.Path))
	})

	return sorted
}
