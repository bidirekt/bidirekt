package rename_environment

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/environmentusage"
)

const (
	EnvironmentRenameMessage        = "environment rename"
	EnvironmentRenamedMessage       = "environment renamed"
	EnvironmentInvalidInputMessage  = "environment invalid input"
	InvalidIDMessage                = "invalid id"
	NewNameIsCurrentMessage         = "new name is the current name"
	EnvironmentNotFoundMessage      = "environment not found"
	EnvironmentAlreadyExistsMessage = "environment already exists"
	EnvironmentInUseMessage         = "environment is in use"

	environmentIDParam = "id"
	newNameFormField   = "name"

	environmentsPath = "/environments"

	renameEnvironmentTemplate        = "rename_environment.html"
	confirmEnvironmentRenameTemplate = "confirm_environment_rename.html"
)

type RenameEnvironmentPage struct {
	Name           string
	EnvironmentURL string
	Running        []environmentusage.RunningRow
	NewName        string
	// NameError is empty while the new name was not refused.
	NameError string
}

type RenameEnvironmentRequestBody struct {
	OldName string `json:"oldName"`
	NewName string `json:"newName"`
}

type RenameEnvironmentResponseBody struct {
	Message string `json:"message"`
}

type EnvironmentInUseResponseBody struct {
	Message      string                         `json:"message"`
	Participants []environmentusage.RunningBody `json:"participants"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ShowEnvironmentRenameResponseBody struct {
	Message      string                         `json:"message"`
	Environment  EnvironmentBody                `json:"environment"`
	Participants []environmentusage.RunningBody `json:"participants"`
}

func toShowEnvironmentRenameResponseBody(output RenameEnvironmentOutput) ShowEnvironmentRenameResponseBody {
	return ShowEnvironmentRenameResponseBody{
		Message:      EnvironmentRenameMessage,
		Environment:  EnvironmentBody{ID: output.Environment.ID, Name: output.Environment.Name},
		Participants: environmentusage.ToRunningBodies(output.Running),
	}
}

func toEnvironmentInUseResponseBody(output RenameEnvironmentOutput) EnvironmentInUseResponseBody {
	return EnvironmentInUseResponseBody{Message: EnvironmentInUseMessage, Participants: environmentusage.ToRunningBodies(output.Running)}
}

func toRenameEnvironmentPage(newName string, output RenameEnvironmentOutput) RenameEnvironmentPage {
	return RenameEnvironmentPage{
		Name:           output.Environment.Name,
		EnvironmentURL: toEnvironmentURL(output.Environment.ID),
		Running:        environmentusage.ToRunningRows(output.Environment.ID, output.Running),
		NewName:        newName,
	}
}

func toEnvironmentURL(id int64) string {
	return environmentsPath + "/" + strconv.FormatInt(id, 10)
}

func newNameRefusedMessage(status RenameEnvironmentStatus) string {
	switch status {
	case NewNameIsCurrent:
		return NewNameIsCurrentMessage
	case NewNameTaken:
		return EnvironmentAlreadyExistsMessage
	}

	return EnvironmentInvalidInputMessage
}
