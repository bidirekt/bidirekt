package set_password

import "time"

const (
	PasswordInvalidMessage string = "the password must have 8 to 128 characters"
	LinkInvalidMessage     string = "this link is no longer valid, ask your admin for a new one"

	tokenField        = "token"
	passwordFormField = "password"

	signInPath = "/sign-in"

	setPasswordTemplate = "set_password.html"
	linkInvalidTemplate = "set_password_link_invalid.html"
)

type SetPasswordPage struct {
	Token     string
	Email     string
	ExpiresAt time.Time
	IsReset   bool
	Field     string
	Message   string
}

type LinkInvalidPage struct {
	Message string
}

const (
	PasswordSetMessage             = "password set"
	SetPasswordInvalidInputMessage = "set password invalid input"
)

type SetPasswordRequestBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type PasswordSetResponseBody struct {
	Message string `json:"message"`
	Email   string `json:"email"`
}
