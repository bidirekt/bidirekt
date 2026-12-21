package generate_link

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	UserNotFoundMessage    string = "user not found"
	UserDeactivatedMessage string = "deactivated users cannot get a link"

	userIDParam = "id"

	generateLinkTemplate = "generate_link.html"

	setPasswordPath = "/set-password?token="
)

type GenerateLinkPage struct {
	Email            string
	Purpose          model.LinkPurpose
	Link             string
	ExpiresAt        time.Time
	ReplacedOpenLink bool
	Message          string
}

const (
	LinkGeneratedMessage            = "link generated"
	GenerateLinkInvalidInputMessage = "generate link invalid input"
)

type GenerateLinkRequestBody struct {
	UUID string `json:"uuid"`
}

type GenerateLinkResponseBody struct {
	Message          string            `json:"message"`
	Email            string            `json:"email"`
	Purpose          model.LinkPurpose `json:"purpose"`
	Link             string            `json:"link"`
	ExpiresAt        time.Time         `json:"expiresAt"`
	ReplacedOpenLink bool              `json:"replacedOpenLink"`
}
