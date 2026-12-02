package create_participant

const (
	ParticipantCreatedMessage       string = "participant created"
	ParticipantInvalidInputMessage  string = "participant invalid input"
	ParticipantAlreadyExistsMessage string = "participant already exists"

	nameFormField = "name"

	participantPathPrefix = "/participants/"
	newParticipantSegment = "new-participant"

	createParticipantTemplate = "create_participant.html"
)

type CreateParticipantRequestBody struct {
	Participant string `json:"participant"`
}

type CreateParticipantResponseBody struct {
	Message string `json:"message"`
}

type CreateParticipantPage struct {
	Name    string
	Field   string
	Message string
}
