package update_profile

const (
	PasswordChangedMessage        string = "password changed"
	CurrentPasswordWrongMessage   string = "the current password is wrong"
	PasswordInvalidMessage        string = "the password must have 8 to 128 characters"
	TooManyProfileAttemptsMessage string = "too many attempts, try again later"

	currentPasswordFormField = "current_password"
	newPasswordFormField     = "new_password"

	profilePath = "/profile"
)

const UpdateProfileInvalidInputMessage = "update profile invalid input"

type UpdateProfileRequestBody struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type UpdateProfileResponseBody struct {
	Message string `json:"message"`
}
