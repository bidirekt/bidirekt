package list_users

import (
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
