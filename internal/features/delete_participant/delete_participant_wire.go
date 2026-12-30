package delete_participant

import (
	"slices"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/participantusage"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	ParticipantDeletionMessage           = "participant deletion"
	ParticipantDeletedMessage            = "participant deleted"
	DeleteParticipantInvalidInputMessage = "delete participant invalid input"
	InvalidNameMessage                   = "invalid name"
	ParticipantNotFoundMessage           = "participant not found"
	ParticipantInUseMessage              = "participant is in use"

	participantParam     = "participant"
	participantNameParam = "name"
	typedNameFormField   = "name"

	participantsPath = "/participants"

	deleteParticipantTemplate = "delete_participant.html"
)

type DeleteParticipantPage struct {
	Name           string
	ParticipantURL string
	InUse          bool
	Versions       string
	Deployments    string
	Checks         string
	NeverPublished bool
	RunningIn      []RunningRow
	Usage          participantusage.Section
	LostGraphs     []model.LostGraph
	// MayNameEachOther is whether a dependent that runs nowhere may be named by the participant, that never ran.
	MayNameEachOther bool
	TypedName        string
	// NameError is empty while the typed name was not refused.
	NameError string
}

type RunningRow struct {
	Environment     model.Environment
	Version         string
	DecommissionURL string
}

type DeleteParticipantRequestBody struct {
	Participant string `json:"participant"`
}

type DeleteParticipantResponseBody struct {
	Message string `json:"message"`
}

type RunningInBody struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// LostGraphBody is why every consumer of the graph is among the dependents. Errors say why the other subgraphs do not
// compose, and are empty when no other one is left.
type LostGraphBody struct {
	Graph  string   `json:"graph"`
	Errors []string `json:"errors"`
}

type ParticipantInUseResponseBody struct {
	Message      string                             `json:"message"`
	RunningIn    []RunningInBody                    `json:"runningIn"`
	Dependents   []participantusage.DependentBody   `json:"dependents"`
	BrokenGraphs []participantusage.BrokenGraphBody `json:"brokenGraphs"`
}

type ShowParticipantDeletionResponseBody struct {
	Message      string                             `json:"message"`
	Participant  string                             `json:"participant"`
	Versions     int                                `json:"versions"`
	Deployments  int                                `json:"deployments"`
	Checks       int                                `json:"checks"`
	Environments []string                           `json:"environments"`
	RunningIn    []RunningInBody                    `json:"runningIn"`
	Dependents   []participantusage.DependentBody   `json:"dependents"`
	BrokenGraphs []participantusage.BrokenGraphBody `json:"brokenGraphs"`
	LostGraphs   []LostGraphBody                    `json:"lostGraphs"`
}

func toShowParticipantDeletionResponseBody(output DeleteParticipantOutput) ShowParticipantDeletionResponseBody {
	return ShowParticipantDeletionResponseBody{
		Message:      ParticipantDeletionMessage,
		Participant:  output.Header.Participant.Name,
		Versions:     output.Header.Versions,
		Deployments:  output.Header.Deployments,
		Checks:       output.Header.Checks,
		Environments: toEnvironmentNames(output.RunningIn),
		RunningIn:    toRunningInBodies(output.RunningIn),
		Dependents:   participantusage.ToDependentBodies(output.Usage.Dependents),
		BrokenGraphs: participantusage.ToBrokenGraphBodies(output.Usage.BrokenGraphs),
		LostGraphs:   toLostGraphBodies(output.Usage.LostGraphs),
	}
}

func toParticipantInUseResponseBody(output DeleteParticipantOutput) ParticipantInUseResponseBody {
	return ParticipantInUseResponseBody{
		Message:      ParticipantInUseMessage,
		RunningIn:    toRunningInBodies(output.RunningIn),
		Dependents:   participantusage.ToDependentBodies(output.Usage.Dependents),
		BrokenGraphs: participantusage.ToBrokenGraphBodies(output.Usage.BrokenGraphs),
	}
}

func toDeleteParticipantPage(output DeleteParticipantOutput) DeleteParticipantPage {
	name := output.Header.Participant.Name

	return DeleteParticipantPage{
		Name:           name,
		ParticipantURL: pages.ParticipantURL(name),
		InUse:          output.Status == ParticipantInUse,
		Versions:       toCounted(output.Header.Versions, "version"),
		Deployments:    toCounted(output.Header.Deployments, "deployment"),
		Checks:         toCounted(output.Header.Checks, "check"),
		NeverPublished: output.Header.Versions == 0,
		RunningIn:      toRunningRows(name, output.RunningIn),
		Usage:          participantusage.ToSection(output.Usage.Dependents, output.Usage.BrokenGraphs),
		LostGraphs:     output.Usage.LostGraphs,
		MayNameEachOther: output.Header.Deployments == 0 && slices.ContainsFunc(output.Usage.Dependents, func(dependent model.ParticipantDependent) bool {
			return len(dependent.Environments) == 0
		}),
	}
}

func toEnvironmentNames(running []model.VersionState) []string {
	names := make([]string, 0, len(running))
	for _, state := range running {
		names = append(names, state.Environment.Name)
	}

	return names
}

func toRunningInBodies(running []model.VersionState) []RunningInBody {
	bodies := make([]RunningInBody, 0, len(running))
	for _, state := range running {
		bodies = append(bodies, RunningInBody{ID: state.Environment.ID, Name: state.Environment.Name, Version: state.RunningVersion})
	}

	return bodies
}

func toLostGraphBodies(lostGraphs []model.LostGraph) []LostGraphBody {
	bodies := make([]LostGraphBody, 0, len(lostGraphs))
	for _, lost := range lostGraphs {
		bodies = append(bodies, LostGraphBody{Graph: lost.Name, Errors: append([]string{}, lost.Errors...)})
	}

	return bodies
}

func toRunningRows(participant string, running []model.VersionState) []RunningRow {
	rows := make([]RunningRow, 0, len(running))
	for _, state := range running {
		rows = append(rows, RunningRow{
			Environment:     state.Environment,
			Version:         state.RunningVersion,
			DecommissionURL: pages.DecommissionURL(participant, state.Environment.ID),
		})
	}

	return rows
}

func typeNameToConfirmMessage(name string) string {
	return "type " + name + " to confirm"
}

func toCounted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(count) + " " + noun + "s"
}
