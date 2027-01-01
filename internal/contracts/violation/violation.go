package violation

import (
	"cmp"
	"slices"
	"strings"
)

type Violation struct {
	ErrorCode string
	Path      string
	Source    string
	Details   map[string]any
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
