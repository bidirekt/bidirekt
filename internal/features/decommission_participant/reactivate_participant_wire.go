package decommission_participant

import "github.com/bidirekt/bidirekt/internal/components/pages"

const (
	ParticipantReactivatedMessage            = "participant reactivated"
	ReactivateParticipantInvalidInputMessage = "reactivate participant invalid input"
	DecommissionNotFoundMessage              = "decommission not found"

	reactivateParticipantTemplate = "reactivate_participant.html"
)

type ReactivateParticipantPage struct {
	Participant        string
	ParticipantURL     string
	Environment        string
	EnvironmentDeleted bool
	ReactivationURL    string
}

type ReactivateParticipantRequestBody struct {
	Participant    string `json:"participant"`
	DecommissionID int64  `json:"decommissionId"`
}

type ReactivateParticipantResponseBody struct {
	Message string `json:"message"`
}

func toReactivateParticipantPage(input ReactivateParticipantInput, output ReactivateParticipantOutput) ReactivateParticipantPage {
	return ReactivateParticipantPage{
		Participant:        input.Participant,
		ParticipantURL:     pages.ParticipantURL(input.Participant),
		Environment:        output.Decommission.EnvironmentName,
		EnvironmentDeleted: !output.Decommission.EnvironmentID.Valid,
		ReactivationURL:    pages.ReactivationURL(input.Participant, input.DecommissionID),
	}
}
