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
