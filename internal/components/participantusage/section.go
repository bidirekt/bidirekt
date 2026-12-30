package participantusage

import (
	"embed"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

// Templates defines "participant_usage", which draws a Section.
//
//go:embed participant_usage.html
var Templates embed.FS

type Section struct {
	Dependents   []DependentRow
	BrokenGraphs []model.BrokenGraph
}

type DependentRow struct {
	Name    string
	URL     string
	Reasons string
}

func ToSection(dependents []model.ParticipantDependent, brokenGraphs []model.BrokenGraph) Section {
	return Section{Dependents: toDependentRows(dependents), BrokenGraphs: brokenGraphs}
}

func toDependentRows(dependents []model.ParticipantDependent) []DependentRow {
	rows := make([]DependentRow, 0, len(dependents))
	for _, dependent := range dependents {
		var reasons []string
		if len(dependent.Environments) > 0 {
			reasons = append(reasons, "running in "+strings.Join(dependent.Environments, ", "))
		}
		if dependent.NewestPublished {
			reasons = append(reasons, "newest published")
		}

		rows = append(rows, DependentRow{Name: dependent.Name, URL: pages.ParticipantURL(dependent.Name), Reasons: strings.Join(reasons, " · ")})
	}

	return rows
}
