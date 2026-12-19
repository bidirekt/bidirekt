package revoke_user_api_key

import "strconv"

const (
	UserNotFoundMessage        string = "user not found"
	APIKeyNotFoundMessage      string = "API key not found"
	APIKeyRevokedMessageFormat string = "API key %s revoked"

	userIDParam   = "id"
	apiKeyIDParam = "keyId"

	revokeUserAPIKeyTemplate = "revoke_user_api_key.html"
)

type RevokeUserAPIKeyPage struct {
	UserID      int64
	APIKeyID    int64
	Name        string
	Email       string
	APIKeysPath string
}

func userAPIKeysPath(userID int64) string {
	return "/users/" + strconv.FormatInt(userID, 10) + "/api-keys"
}

const (
	APIKeyRevokedMessage                = "API key revoked"
	RevokeUserAPIKeyInvalidInputMessage = "revoke user API key invalid input"
)

type RevokeUserAPIKeyRequestBody struct {
	UUID  string `json:"uuid"`
	KeyID int64  `json:"keyId"`
}

type RevokeUserAPIKeyResponseBody struct {
	Message string `json:"message"`
}
