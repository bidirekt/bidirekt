package decommission_participant

import (
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/participantusage"
	"github.com/guregu/null"
)

const (
	ParticipantDecommissionMessage             = "participant decommission"
	ParticipantDecommissionedMessage           = "participant decommissioned"
	DecommissionParticipantInvalidInputMessage = "decommission participant invalid input"
	InvalidNameMessage                         = "invalid name"
	InvalidEnvironmentIDMessage                = "invalid environmentId"
	ParticipantNotFoundMessage                 = "participant not found"
	EnvironmentNotFoundMessage                 = "environment not found"
	ParticipantNeverRanMessage                 = "participant never ran in this environment"
	ParticipantAlreadyDecommissionedMessage    = "participant is already decommissioned in this environment"

	participantParam     = "participant"
	environmentIDQuery   = "environmentId"
	participantNameParam = "name"
	idParam              = "id"

	participantsPath = "/participants"

	decommissionParticipantTemplate = "decommission_participant.html"
)

type DecommissionParticipantPage struct {
	Participant     string
	ParticipantURL  string
	Environment     string
	DecommissionURL string
	// Version is empty while the participant does not run there.
	Version string
	InUse   bool
	Usage   participantusage.Section
}

type DecommissionParticipantRequestBody struct {
	Participant   string `json:"participant"`
	EnvironmentID int64  `json:"environmentId"`
}

type DecommissionParticipantResponseBody struct {
	Message string `json:"message"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ShowParticipantDecommissionResponseBody struct {
	Message      string                             `json:"message"`
	Participant  string                             `json:"participant"`
	Environment  EnvironmentBody                    `json:"environment"`
	Version      null.String                        `json:"version"`
	Dependents   []participantusage.DependentBody   `json:"dependents"`
	BrokenGraphs []participantusage.BrokenGraphBody `json:"brokenGraphs"`
}

func toShowParticipantDecommissionResponseBody(output DecommissionParticipantOutput) ShowParticipantDecommissionResponseBody {
	return ShowParticipantDecommissionResponseBody{
		Message:      ParticipantDecommissionMessage,
		Participant:  output.Participant.Name,
		Environment:  EnvironmentBody{ID: output.Environment.ID, Name: output.Environment.Name},
		Version:      output.Version,
		Dependents:   participantusage.ToDependentBodies(output.Usage.Dependents),
		BrokenGraphs: participantusage.ToBrokenGraphBodies(output.Usage.BrokenGraphs),
	}
}

func toDecommissionParticipantPage(output DecommissionParticipantOutput) DecommissionParticipantPage {
	return DecommissionParticipantPage{
		Participant:     output.Participant.Name,
		ParticipantURL:  pages.ParticipantURL(output.Participant.Name),
		Environment:     output.Environment.Name,
		DecommissionURL: pages.DecommissionURL(output.Participant.Name, output.Environment.ID),
		Version:         output.Version.String,
		InUse:           output.Usage.InUse(),
		Usage:           participantusage.ToSection(output.Usage.Dependents, output.Usage.BrokenGraphs),
	}
}
