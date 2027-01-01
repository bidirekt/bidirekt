package breakreport

import (
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

type Report struct {
	Verdict  Phrase                       `json:"verdict"`
	Compared Phrase                       `json:"compared"`
	Results  map[string]CounterpartResult `json:"results"`
}

type CounterpartResult struct {
	Deployable bool `json:"deployable"`
	// ParticipantVersion is nil when the Members of a composed graph stand in for it.
	ParticipantVersion *null.String      `json:"participantVersion,omitempty"`
	Members            map[string]string `json:"members,omitempty"`
	Header             Phrase            `json:"header"`
	Resources          []Resource        `json:"resources"`
	Fields             []FieldBlock      `json:"fields"`
}

// Breaks counts each line and each field block once, however many breaks it was drawn from.
func (this CounterpartResult) Breaks() int {
	breaks := len(this.Fields)
	for _, resource := range this.Resources {
		breaks += len(resource.Lines)
		for _, interaction := range resource.Interactions {
			breaks += len(interaction.Lines)
		}
	}

	return breaks
}

type Resource struct {
	// Resource is the protocol and what identifies the resource in it.
	Resource map[string]string `json:"resource"`
	Title    Phrase            `json:"title"`
	// Lines are the breaks of the whole resource.
	Lines        []Line        `json:"lines"`
	Interactions []Interaction `json:"interactions"`
}

type Interaction struct {
	Interaction string `json:"interaction"`
	Lines       []Line `json:"lines"`
}

type Line struct {
	Text   Phrase              `json:"text"`
	Causes []Phrase            `json:"causes"`
	Fixes  []Fix               `json:"fixes"`
	Graph  null.String         `json:"graph"`
	Breaks []model.ReportBreak `json:"breaks"`
}

type Fix struct {
	Participant   string `json:"participant"`
	BeingDeployed bool   `json:"beingDeployed"`
	Action        string `json:"action"`
}

type FieldBlock struct {
	Field  Phrase      `json:"field"`
	Text   Phrase      `json:"text"`
	Fixes  []Fix       `json:"fixes"`
	Places []Place     `json:"places"`
	Graph  null.String `json:"graph"`
}

type Place struct {
	At     Phrase              `json:"at"`
	Breaks []model.ReportBreak `json:"breaks"`
}

func withListsPresent(resources []Resource) []Resource {
	resources = present(resources)
	for i := range resources {
		resources[i].Lines = withLineListsPresent(resources[i].Lines)
		resources[i].Interactions = present(resources[i].Interactions)
		for j := range resources[i].Interactions {
			resources[i].Interactions[j].Lines = withLineListsPresent(resources[i].Interactions[j].Lines)
		}
	}

	return resources
}

func withLineListsPresent(lines []Line) []Line {
	lines = present(lines)
	for i := range lines {
		lines[i].Causes, lines[i].Fixes, lines[i].Breaks = present(lines[i].Causes), present(lines[i].Fixes), present(lines[i].Breaks)
	}

	return lines
}

func present[T any](items []T) []T {
	if items == nil {
		return []T{}
	}

	return items
}
