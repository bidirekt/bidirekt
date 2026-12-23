package model_test

import (
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

var keyExpiry = time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)

func TestAPIKey_IsExpiredAt_NeverWithoutAnExpiry(t *testing.T) {
	key := &model.APIKey{}

	assert.False(t, key.IsExpiredAt(keyExpiry.AddDate(100, 0, 0)))
}

func TestAPIKey_IsExpiredAt_NotYetBeforeItsExpiry(t *testing.T) {
	key := &model.APIKey{ExpiresAt: null.TimeFrom(keyExpiry)}

	assert.False(t, key.IsExpiredAt(keyExpiry.Add(-time.Second)))
}

func TestAPIKey_IsExpiredAt_ExactlyAtItsExpiry(t *testing.T) {
	key := &model.APIKey{ExpiresAt: null.TimeFrom(keyExpiry)}

	assert.True(t, key.IsExpiredAt(keyExpiry))
}

func TestAPIKey_IsExpiredAt_AfterItsExpiry(t *testing.T) {
	key := &model.APIKey{ExpiresAt: null.TimeFrom(keyExpiry)}

	assert.True(t, key.IsExpiredAt(keyExpiry.Add(time.Second)))
}

func TestFormatAPIKey_PrefixesTheSecretAndShowsItsFirstEightCharacters(t *testing.T) {
	key, displayPrefix := model.FormatAPIKey("", "Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI")

	assert.Equal(t, "bdk_Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI", key)
	assert.Equal(t, "bdk_Zm9vYmFy", displayPrefix)
}

func TestIsAPIKey_OnlyWithTheKeyPrefix(t *testing.T) {
	assert.True(t, model.IsAPIKey("bdk_Zm9vYmFy"))
	assert.False(t, model.IsAPIKey("eyJhbGciOiJIUzI1NiJ9.e30.c2ln"))
	assert.False(t, model.IsAPIKey("BDK_Zm9vYmFy"))
}

func TestFormatAPIKey_PutsTheTenantAsHexBeforeTheSecretAndShowsTheSecretAfterAnElidedTenant(t *testing.T) {
	key, displayPrefix := model.FormatAPIKey("0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b", "Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI")

	assert.Equal(t, "bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b_Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI", key)
	assert.Equal(t, "bdk_…_Zm9vYmFy", displayPrefix)
}

func TestAPIKeyTenant_ReadsTheTenantOfAMultiTenantKey(t *testing.T) {
	tenant, ok := model.APIKeyTenant("bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b_Zm9vYmFy_LWJh")

	assert.True(t, ok)
	assert.Equal(t, "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b", tenant)
}

func TestAPIKeyTenant_RefusesAKeyWithoutAWellFormedTenant(t *testing.T) {
	for _, key := range []string{
		"bdk_Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI",
		"bdk_0B6F1E9C6D2A4C8E9F3B7A1D2E3F4A5B_Zm9vYmFy",
		"bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5_Zm9vYmFy",
		"bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5bZm9vYmFy",
		"bdk_0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b_Zm9vYmFy",
		"bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5g_Zm9vYmFy",
		"bdk_0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b",
		"0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b_Zm9vYmFy",
	} {
		t.Run(key, func(t *testing.T) {
			_, ok := model.APIKeyTenant(key)

			assert.False(t, ok)
		})
	}
}
