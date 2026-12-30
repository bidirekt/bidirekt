package participantusage

import "github.com/bidirekt/bidirekt/internal/model"

type DependentBody struct {
	Participant     string   `json:"participant"`
	Environments    []string `json:"environments"`
	NewestPublished bool     `json:"newestPublished"`
}

type BrokenGraphBody struct {
	Graph       string   `json:"graph"`
	Environment string   `json:"environment"`
	Errors      []string `json:"errors"`
}

func ToDependentBodies(dependents []model.ParticipantDependent) []DependentBody {
	bodies := make([]DependentBody, 0, len(dependents))
	for _, dependent := range dependents {
		bodies = append(bodies, DependentBody{
			Participant:     dependent.Name,
			Environments:    append([]string{}, dependent.Environments...),
			NewestPublished: dependent.NewestPublished,
		})
	}

	return bodies
}

func ToBrokenGraphBodies(brokenGraphs []model.BrokenGraph) []BrokenGraphBody {
	bodies := make([]BrokenGraphBody, 0, len(brokenGraphs))
	for _, broken := range brokenGraphs {
		bodies = append(bodies, BrokenGraphBody{Graph: broken.Name, Environment: broken.Environment.Name, Errors: broken.Errors})
	}

	return bodies
}
