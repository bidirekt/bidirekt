package setup_admin

import (
	"encoding/json"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	EmailInvalidMessage    string = "invalid email"
	PasswordInvalidMessage string = "the password must have 8 to 128 characters"

	emailFormField    = "email"
	passwordFormField = "password"

	signInPath = "/sign-in"
	homePath   = "/"

	setupTemplate = "setup.html"
)

type SetupPage struct {
	Email   string
	Field   string
	Message string
}

const (
	AdminCreatedMessage           = "admin created"
	SetupAdminInvalidInputMessage = "setup invalid input"
)

type SetupAdminRequestBody struct {
	Email    string          `json:"email"`
	Password string          `json:"password"`
	UUID     json.RawMessage `json:"uuid"`
}

type AdminCreatedResponseBody struct {
	Message string   `json:"message"`
	User    UserBody `json:"user"`
}

type UserBody struct {
	UUID       string           `json:"uuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
	State      model.UserState  `json:"state"`
}
