package revoke_api_key

const (
	APIKeyNotFoundMessage      string = "API key not found"
	APIKeyRevokedMessageFormat string = "API key %s revoked"

	apiKeyIDParam = "id"

	profilePath = "/profile"

	revokeAPIKeyTemplate = "revoke_api_key.html"
)

type RevokeAPIKeyPage struct {
	APIKeyID int64
	Name     string
}

const (
	APIKeyRevokedMessage            = "API key revoked"
	RevokeAPIKeyInvalidInputMessage = "revoke API key invalid input"
)

type RevokeAPIKeyRequestBody struct {
	ID int64 `json:"id"`
}

type RevokeAPIKeyResponseBody struct {
	Message string `json:"message"`
}
