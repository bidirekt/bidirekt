package model

import (
	"strings"
	"time"

	"github.com/guregu/null"
)

const (
	APIKeyPrefix                = "bdk_"
	apiKeyDisplayedSecretLength = 8
	apiKeyTenantLength          = 32
	apiKeyTenantSeparator       = "_"
	apiKeyHiddenTenant          = "…"
)

func FormatAPIKey(tenant, secret string) (key, displayPrefix string) {
	displayedSecret := secret[:apiKeyDisplayedSecretLength]
	if tenant == "" {
		return APIKeyPrefix + secret, APIKeyPrefix + displayedSecret
	}

	return APIKeyPrefix + strings.ReplaceAll(tenant, "-", "") + apiKeyTenantSeparator + secret,
		APIKeyPrefix + apiKeyHiddenTenant + apiKeyTenantSeparator + displayedSecret
}

func IsAPIKey(credential string) bool {
	return strings.HasPrefix(credential, APIKeyPrefix)
}

func APIKeyTenant(key string) (tenant string, ok bool) {
	rest, found := strings.CutPrefix(key, APIKeyPrefix)
	if !found || len(rest) <= apiKeyTenantLength || rest[apiKeyTenantLength:apiKeyTenantLength+1] != apiKeyTenantSeparator {
		return "", false
	}

	hex := rest[:apiKeyTenantLength]
	if strings.Trim(hex, "0123456789abcdef") != "" {
		return "", false
	}

	return hex[0:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:], true
}

type APIKey struct {
	ID            int64
	UserID        int64
	KeyHash       []byte
	DisplayPrefix string
	Name          string
	Permission    Permission
	CreatedAt     time.Time
	LastUsedAt    null.Time
	ExpiresAt     null.Time
}

func (this *APIKey) IsExpiredAt(now time.Time) bool {
	return this.ExpiresAt.Valid && !now.Before(this.ExpiresAt.Time)
}
