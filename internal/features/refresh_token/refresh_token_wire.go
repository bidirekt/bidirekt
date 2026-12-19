package refresh_token

const (
	refreshTokenPath = "/api/refresh-token"

	TokenRefreshedMessage           = "token refreshed"
	RefreshTokenInvalidMessage      = "invalid refresh token"
	RefreshTokenInvalidInputMessage = "refresh token invalid input"
)

type RefreshTokenRequestBody struct {
	RefreshToken string `json:"refreshToken"`
}

type TokenRefreshedResponseBody struct {
	Message   string `json:"message"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}
