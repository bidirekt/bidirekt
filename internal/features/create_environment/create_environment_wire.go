package create_environment

const (
	EnvironmentCreatedMessage       string = "environment created"
	EnvironmentInvalidInputMessage  string = "environment invalid input"
	EnvironmentAlreadyExistsMessage string = "environment already exists"

	nameFormField  = "name"
	afterFormField = "after"

	environmentPathPrefix = "/environments/"

	createEnvironmentTemplate = "create_environment.html"
)

type CreateEnvironmentRequestBody struct {
	Environment string `json:"environment"`
	After       string `json:"after,omitempty"`
}

type CreateEnvironmentResponseBody struct {
	Message string `json:"message"`
}

type CreateEnvironmentPage struct {
	Name         string
	After        string
	Environments []string
	Field        string
	Message      string
}

func environmentNotFoundMessage(name string) string {
	return "environment " + name + " not found"
}
