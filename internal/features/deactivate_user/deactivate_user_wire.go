package deactivate_user

import "strconv"

const (
	UserNotFoundMessage          string = "user not found"
	UserDeactivatedMessageFormat string = "user deactivated: %s — their sessions ended and their API keys were revoked"

	userIDParam = "id"
	pageParam   = "page"

	usersPath = "/users"

	deactivateUserTemplate = "deactivate_user.html"
)

type DeactivateUserPage struct {
	UserID     int64
	Email      string
	ReturnPage int64
	UsersPath  string
}

func usersPathFor(page int64) string {
	if page == 0 {
		return usersPath
	}

	return usersPath + "?" + pageParam + "=" + strconv.FormatInt(page, 10)
}

const (
	UserDeactivatedMessage            = "user deactivated"
	UserAlreadyDeactivatedMessage     = "user already deactivated"
	DeactivateUserInvalidInputMessage = "deactivate user invalid input"
)

type DeactivateUserRequestBody struct {
	UUID string `json:"uuid"`
}

type DeactivateUserResponseBody struct {
	Message string `json:"message"`
}
