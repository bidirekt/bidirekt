package delete_environment

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/environmentusage"
	"github.com/bidirekt/bidirekt/internal/components/pages"
)

const (
	EnvironmentDeletionMessage           = "environment deletion"
	EnvironmentDeletedMessage            = "environment deleted"
	DeleteEnvironmentInvalidInputMessage = "delete environment invalid input"
	InvalidIDMessage                     = "invalid id"
	EnvironmentNotFoundMessage           = "environment not found"
	EnvironmentInUseMessage              = "environment is in use"

	environmentIDParam = "id"
	typedNameFormField = "name"

	environmentsPath = "/environments"

	deleteEnvironmentTemplate = "delete_environment.html"
)

type DeleteEnvironmentPage struct {
	Name           string
	EnvironmentURL string
	Running        []environmentusage.RunningRow
	Deployments    string
	Checks         string
	TypedName      string
	// NameError is empty while the typed name was not refused.
	NameError string
}

type DeleteEnvironmentRequestBody struct {
	ID int64 `json:"id"`
}

type DeleteEnvironmentResponseBody struct {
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

type ShowEnvironmentDeletionResponseBody struct {
	Message      string                         `json:"message"`
	Environment  EnvironmentBody                `json:"environment"`
	Deployments  int                            `json:"deployments"`
	Checks       int                            `json:"checks"`
	Participants []environmentusage.RunningBody `json:"participants"`
}

func toShowEnvironmentDeletionResponseBody(output DeleteEnvironmentOutput) ShowEnvironmentDeletionResponseBody {
	return ShowEnvironmentDeletionResponseBody{
		Message:      EnvironmentDeletionMessage,
		Environment:  EnvironmentBody{ID: output.Header.Environment.ID, Name: output.Header.Environment.Name},
		Deployments:  output.Header.Deployments,
		Checks:       output.Header.Checks,
		Participants: environmentusage.ToRunningBodies(output.Running),
	}
}

func toEnvironmentInUseResponseBody(output DeleteEnvironmentOutput) EnvironmentInUseResponseBody {
	return EnvironmentInUseResponseBody{Message: EnvironmentInUseMessage, Participants: environmentusage.ToRunningBodies(output.Running)}
}

func toDeleteEnvironmentPage(output DeleteEnvironmentOutput) DeleteEnvironmentPage {
	environment := output.Header.Environment

	return DeleteEnvironmentPage{
		Name:           environment.Name,
		EnvironmentURL: environmentsPath + "/" + strconv.FormatInt(environment.ID, 10),
		Running:        environmentusage.ToRunningRows(environment.ID, output.Running),
		Deployments:    pages.ToCounted(output.Header.Deployments, "deployment"),
		Checks:         pages.ToCounted(output.Header.Checks, "check"),
	}
}

func typeNameToConfirmMessage(name string) string {
	return "type " + name + " to confirm"
}
