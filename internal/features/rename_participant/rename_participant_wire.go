package rename_participant

import "github.com/bidirekt/bidirekt/internal/components/pages"

const (
	ParticipantRenamedMessage            = "participant renamed"
	RenameParticipantInvalidInputMessage = "rename participant invalid input"
	NewNameIsCurrentMessage              = "new name is the current name"
	ParticipantNotFoundMessage           = "participant not found"
	ParticipantAlreadyPublishedMessage   = "participant already published"
	ParticipantAlreadyExistsMessage      = "participant already exists"

	participantNameParam = "name"
	newNameFormField     = "name"

	participantsPath = "/participants"

	renameParticipantTemplate        = "rename_participant.html"
	confirmParticipantRenameTemplate = "confirm_participant_rename.html"
)

type RenameParticipantPage struct {
	Name           string
	ParticipantURL string
	Published      bool
	NewName        string
	// NameError is empty while the new name was not refused.
	NameError string
}

type RenameParticipantRequestBody struct {
	Participant string `json:"participant"`
	NewName     string `json:"newName"`
}

type RenameParticipantResponseBody struct {
	Message string `json:"message"`
}

func toRenameParticipantPage(input RenameParticipantInput, output RenameParticipantOutput) RenameParticipantPage {
	return RenameParticipantPage{
		Name:           input.Participant,
		ParticipantURL: pages.ParticipantURL(input.Participant),
		Published:      output.Status == ParticipantAlreadyPublished,
		NewName:        input.NewName,
	}
}

func newNameRefusedMessage(output RenameParticipantOutput) string {
	switch output.Status {
	case NewNameIsCurrent:
		return NewNameIsCurrentMessage
	case NewNameTaken:
		return ParticipantAlreadyExistsMessage
	}

	return output.Message
}
