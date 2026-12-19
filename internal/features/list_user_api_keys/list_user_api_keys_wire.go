package list_user_api_keys

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	UserNotFoundMessage string = "user not found"

	userIDParam = "id"
	pageParam   = "page"

	displayPrefixEllipsis = "…"

	listUserAPIKeysTemplate = "list_user_api_keys.html"
)

type ListUserAPIKeysPage struct {
	UserID  int64
	Email   string
	APIKeys []APIKeyRow
	Pager   pages.Pager
}

type APIKeyRow struct {
	ID            int64
	Name          string
	DisplayPrefix string
	Permission    model.Permission
	ActsAs        model.Permission
	CreatedAt     time.Time
	LastUsedAt    null.Time
	ExpiresAt     null.Time
	Expired       bool
}

func toAPIKeyRows(keys []*model.APIKey, ownerPermission model.Permission, now time.Time) []APIKeyRow {
	rows := make([]APIKeyRow, 0, len(keys))
	for _, key := range keys {
		row := APIKeyRow{
			ID:            key.ID,
			Name:          key.Name,
			DisplayPrefix: key.DisplayPrefix + displayPrefixEllipsis,
			Permission:    key.Permission,
			CreatedAt:     key.CreatedAt,
			LastUsedAt:    key.LastUsedAt,
			ExpiresAt:     key.ExpiresAt,
			Expired:       key.IsExpiredAt(now),
		}
		if capped := key.Permission.CappedBy(ownerPermission); capped != key.Permission {
			row.ActsAs = capped
		}
		rows = append(rows, row)
	}

	return rows
}

const (
	userUUIDParam = "uuid"

	UserAPIKeysListedMessage = "API keys listed"
	InvalidUUIDMessage       = "invalid uuid"
	InvalidPageMessage       = "invalid page"
	PageNotFoundMessage      = "page not found"
)

type ListUserAPIKeysResponseBody struct {
	Message   string       `json:"message"`
	User      UserBody     `json:"user"`
	APIKeys   []APIKeyBody `json:"apiKeys"`
	Page      int64        `json:"page"`
	PageCount int64        `json:"pageCount"`
	Total     int          `json:"total"`
}

type UserBody struct {
	UUID  string `json:"uuid"`
	Email string `json:"email"`
}

type APIKeyBody struct {
	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	DisplayPrefix string           `json:"displayPrefix"`
	Permission    model.Permission `json:"permission"`
	ActsAs        model.Permission `json:"actsAs"`
	CreatedAt     time.Time        `json:"createdAt"`
	LastUsedAt    null.Time        `json:"lastUsedAt"`
	ExpiresAt     null.Time        `json:"expiresAt"`
	Expired       bool             `json:"expired"`
}

func toListUserAPIKeysResponseBody(page, pageCount int64, output ListUserAPIKeysOutput, now time.Time) ListUserAPIKeysResponseBody {
	body := ListUserAPIKeysResponseBody{
		Message:   UserAPIKeysListedMessage,
		User:      UserBody{UUID: output.User.UUID, Email: output.User.Email},
		APIKeys:   make([]APIKeyBody, 0, len(output.Keys)),
		Page:      page,
		PageCount: pageCount,
		Total:     output.Total,
	}
	for _, key := range output.Keys {
		body.APIKeys = append(body.APIKeys, APIKeyBody{
			ID:            key.ID,
			Name:          key.Name,
			DisplayPrefix: key.DisplayPrefix,
			Permission:    key.Permission,
			ActsAs:        key.Permission.CappedBy(output.User.Permission),
			CreatedAt:     key.CreatedAt,
			LastUsedAt:    key.LastUsedAt,
			ExpiresAt:     key.ExpiresAt,
			Expired:       key.IsExpiredAt(now),
		})
	}

	return body
}
