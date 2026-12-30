package show_profile

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	profilePath = "/profile"
	pageParam   = "page"
	firstPage   = 1

	displayPrefixEllipsis = "…"

	showProfileTemplate = "show_profile.html"
)

var permissionDescriptions = map[model.Permission]string{
	model.PermissionRead:  "Sees every data screen and their own profile; runs can-i-deploy and validate.",
	model.PermissionWrite: "Everything read does, plus publishing contracts, recording deployments, and creating participants and environments.",
	model.PermissionAdmin: "Everything write can do, plus managing users, decommissioning participants, and renaming and deleting participants and environments. The only admin of this broker.",
}

type ShowProfilePage struct {
	Email                 string
	Permission            model.Permission
	PermissionDescription string
	Field                 string
	Message               string
	APIKeys               []APIKeyRow
	Pager                 pages.Pager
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
	ProfileShownMessage = "profile shown"
	InvalidPageMessage  = "invalid page"
	PageNotFoundMessage = "page not found"
)

type ShowProfileResponseBody struct {
	Message   string       `json:"message"`
	User      UserBody     `json:"user"`
	APIKeys   []APIKeyBody `json:"apiKeys"`
	Page      int64        `json:"page"`
	PageCount int64        `json:"pageCount"`
	Total     int          `json:"total"`
}

type UserBody struct {
	UUID       string           `json:"uuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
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

func toShowProfileResponseBody(principal access.Principal, page, pageCount int64, output ShowProfileOutput, now time.Time) ShowProfileResponseBody {
	body := ShowProfileResponseBody{
		Message:   ProfileShownMessage,
		User:      UserBody{UUID: principal.UserUUID, Email: principal.Email, Permission: principal.Permission},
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
			ActsAs:        key.Permission.CappedBy(principal.Permission),
			CreatedAt:     key.CreatedAt,
			LastUsedAt:    key.LastUsedAt,
			ExpiresAt:     key.ExpiresAt,
			Expired:       key.IsExpiredAt(now),
		})
	}

	return body
}
