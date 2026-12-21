package set_initial_password

const (
	PasswordSetMessage                    = "password set"
	AdminNotFoundMessage                  = "no such admin"
	PasswordAlreadySetMessage             = "password already set"
	PasswordInvalidMessage                = "the password must have 8 to 128 characters"
	SetInitialPasswordInvalidInputMessage = "set initial password invalid input"
)

type SetInitialPasswordRequestBody struct {
	Password string `json:"password"`
}

type PasswordSetResponseBody struct {
	Message string `json:"message"`
	Email   string `json:"email"`
}
