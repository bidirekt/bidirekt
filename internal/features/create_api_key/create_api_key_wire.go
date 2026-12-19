package create_api_key

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	NameMissingMessage        string = "name is required"
	NameTooLongMessage        string = "name has at most 100 characters"
	PermissionInvalidMessage  string = "choose read or write"
	PermissionAboveOwnMessage string = "you can't give more than your own permission"
	ExpirationInvalidMessage  string = "choose 30, 90, 365 days or never"

	nameFormField       = "name"
	permissionFormField = "permission"
	expirationFormField = "expiration"

	defaultExpiration = "90"

	newAPIKeyPath = "/profile/api-keys/new"

	createAPIKeyTemplate = "create_api_key.html"
)

type CreateAPIKeyPage struct {
	Name       string
	Permission string
	Expiration string
	Field      string
	Message    string
	Key        string
}

const (
	APIKeyCreatedMessage            = "API key created"
	ApiExpirationInvalidMessage     = "expiresInDays must be 30, 90, 365 or null for never"
	CreateAPIKeyInvalidInputMessage = "create API key invalid input"
)

type CreateAPIKeyRequestBody struct {
	Name          string `json:"name"`
	Permission    string `json:"permission"`
	ExpiresInDays *int   `json:"expiresInDays"`
}

type CreateAPIKeyResponseBody struct {
	Message string     `json:"message"`
	Key     string     `json:"key"`
	APIKey  APIKeyBody `json:"apiKey"`
}

type APIKeyBody struct {
	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	DisplayPrefix string           `json:"displayPrefix"`
	Permission    model.Permission `json:"permission"`
	CreatedAt     time.Time        `json:"createdAt"`
	ExpiresAt     null.Time        `json:"expiresAt"`
}
