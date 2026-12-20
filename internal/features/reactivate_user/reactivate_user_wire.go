package reactivate_user

import "strconv"

const (
	UserNotFoundMessage    string = "user not found"
	UserReactivatedMessage string = "user reactivated: "

	userIDParam = "id"
	pageParam   = "page"

	usersPath = "/users"
)

func usersPathFor(page int64) string {
	if page == 0 {
		return usersPath
	}

	return usersPath + "?" + pageParam + "=" + strconv.FormatInt(page, 10)
}

const (
	UserReactivatedApiMessage         = "user reactivated"
	UserAlreadyActiveMessage          = "user already active"
	ReactivateUserInvalidInputMessage = "reactivate user invalid input"
)

type ReactivateUserRequestBody struct {
	UUID string `json:"uuid"`
}

type ReactivateUserResponseBody struct {
	Message string `json:"message"`
}
