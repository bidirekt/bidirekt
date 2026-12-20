package sign_out

const (
	signOutPath    = "/sign-out"
	apiSignOutPath = "/api/sign-out"
	signInPath     = "/sign-in"

	SignedOutMessage           = "signed out"
	SignOutInvalidInputMessage = "sign out invalid input"
)

type SignOutRequestBody struct {
	RefreshToken string `json:"refreshToken"`
}

type SignOutResponseBody struct {
	Message string `json:"message"`
}
