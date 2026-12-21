package invite_user

import (
	"encoding/json"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	EmailInvalidMessage      string = "invalid email"
	PermissionInvalidMessage string = "invalid permission"
	EmailAlreadyInUseMessage string = "email already in use"

	emailFormField      = "email"
	permissionFormField = "permission"

	inviteUserTemplate = "invite_user.html"

	setPasswordPath = "/set-password?token="
)

type InviteUserPage struct {
	Email      string
	Permission string
	Field      string
	Message    string
	Link       string
	ExpiresAt  time.Time
}

const (
	UserInvitedMessage            = "user invited"
	InviteUserInvalidInputMessage = "invite user invalid input"
)

type InviteUserRequestBody struct {
	Email      string          `json:"email"`
	Permission string          `json:"permission"`
	UUID       json.RawMessage `json:"uuid"`
}

type UserInvitedResponseBody struct {
	Message string    `json:"message"`
	User    UserBody  `json:"user"`
	Link    *LinkBody `json:"link,omitempty"`
}

type EmailAlreadyInUseResponseBody struct {
	Message string   `json:"message"`
	User    UserBody `json:"user"`
}

type UserBody struct {
	UUID       string           `json:"uuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
	State      model.UserState  `json:"state"`
}

type LinkBody struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func toUserInvitedResponseBody(output InviteUserOutput) UserInvitedResponseBody {
	body := UserInvitedResponseBody{Message: UserInvitedMessage, User: toUserBody(output.User)}
	if output.Link != "" {
		body.Link = &LinkBody{URL: output.Link, ExpiresAt: output.ExpiresAt}
	}

	return body
}

func toUserBody(user *model.User) UserBody {
	return UserBody{UUID: user.UUID, Email: user.Email, Permission: user.Permission, State: user.State()}
}
