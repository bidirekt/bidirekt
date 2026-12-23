package setup_tenant

import "github.com/bidirekt/bidirekt/internal/model"

const (
	AdminCreatedMessage            = "admin created"
	AdminAlreadyCreatedMessage     = "admin already created"
	EmailInvalidMessage            = "invalid email"
	AnotherAdminExistsMessage      = "another admin already exists"
	EmailTakenByAnotherUserMessage = "email already in use"
	SetupTenantInvalidInputMessage = "setup tenant invalid input"
)

type SetupTenantRequestBody struct {
	Email string `json:"email"`
}

type AdminResponseBody struct {
	Message string   `json:"message"`
	User    UserBody `json:"user"`
}

type UserBody struct {
	UUID       string           `json:"uuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
	State      model.UserState  `json:"state"`
}

func toAdminResponseBody(message string, user *model.User) AdminResponseBody {
	return AdminResponseBody{
		Message: message,
		User:    UserBody{UUID: user.UUID, Email: user.Email, Permission: user.Permission, State: user.State()},
	}
}
