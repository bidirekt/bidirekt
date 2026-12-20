package list_users

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	pageParam = "page"

	listUsersTemplate = "list_users.html"
)

type ListUsersPage struct {
	Users []*model.User
	Pager pages.Pager
}

const (
	UsersListedMessage  = "users listed"
	InvalidPageMessage  = "invalid page"
	PageNotFoundMessage = "page not found"
)

type ListUsersResponseBody struct {
	Message   string     `json:"message"`
	Users     []UserBody `json:"users"`
	Page      int64      `json:"page"`
	PageCount int64      `json:"pageCount"`
	Total     int        `json:"total"`
}

type UserBody struct {
	UUID       string           `json:"uuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
	State      model.UserState  `json:"state"`
	CreatedAt  time.Time        `json:"createdAt"`
}

func toListUsersResponseBody(page, pageCount int64, output ListUsersOutput) ListUsersResponseBody {
	body := ListUsersResponseBody{
		Message:   UsersListedMessage,
		Users:     make([]UserBody, 0, len(output.Users)),
		Page:      page,
		PageCount: pageCount,
		Total:     output.Total,
	}
	for _, user := range output.Users {
		body.Users = append(body.Users, UserBody{
			UUID:       user.UUID,
			Email:      user.Email,
			Permission: user.Permission,
			State:      user.State(),
			CreatedAt:  user.CreatedAt,
		})
	}

	return body
}
