package request_password_reset

const (
	PasswordResetRequestedMessage           = "if the email has an account, a link is on its way"
	RequestPasswordResetInvalidInputMessage = "request password reset invalid input"
)

type RequestPasswordResetRequestBody struct {
	Email string `json:"email"`
}

type RequestPasswordResetResponseBody struct {
	Message string `json:"message"`
}
