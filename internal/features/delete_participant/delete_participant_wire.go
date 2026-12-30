package delete_participant

import (
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/participantusage"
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
	RunsIn         string
	Usage          participantusage.Section
	TypedName      string
	// NameError is empty while the typed name was not refused.
	NameError string
}

type DeleteParticipantRequestBody struct {
	Participant string `json:"participant"`
}

type DeleteParticipantResponseBody struct {
	Message string `json:"message"`
}

type ParticipantInUseResponseBody struct {
	Message      string                             `json:"message"`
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
	Dependents   []participantusage.DependentBody   `json:"dependents"`
	BrokenGraphs []participantusage.BrokenGraphBody `json:"brokenGraphs"`
}

func toShowParticipantDeletionResponseBody(output DeleteParticipantOutput) ShowParticipantDeletionResponseBody {
	return ShowParticipantDeletionResponseBody{
		Message:      ParticipantDeletionMessage,
		Participant:  output.Header.Participant.Name,
		Versions:     output.Header.Versions,
		Deployments:  output.Header.Deployments,
		Checks:       output.Header.Checks,
		Environments: append([]string{}, output.Environments...),
		Dependents:   participantusage.ToDependentBodies(output.Usage.Dependents),
		BrokenGraphs: participantusage.ToBrokenGraphBodies(output.Usage.BrokenGraphs),
	}
}

func toParticipantInUseResponseBody(output DeleteParticipantOutput) ParticipantInUseResponseBody {
	return ParticipantInUseResponseBody{
		Message:      ParticipantInUseMessage,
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
		RunsIn:         toSentenceList(output.Environments),
		Usage:          participantusage.ToSection(output.Usage.Dependents, output.Usage.BrokenGraphs),
	}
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

func toSentenceList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}

	last := len(names) - 1

	return strings.Join(names[:last], ", ") + " and " + names[last]
}
