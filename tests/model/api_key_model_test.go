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
	key, displayPrefix := model.FormatAPIKey("Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI")

	assert.Equal(t, "bdk_Zm9vYmFyLWJhei1xdXV4LXNlY3JldC1rZXktMzI", key)
	assert.Equal(t, "bdk_Zm9vYmFy", displayPrefix)
}

func TestIsAPIKey_OnlyWithTheKeyPrefix(t *testing.T) {
	assert.True(t, model.IsAPIKey("bdk_Zm9vYmFy"))
	assert.False(t, model.IsAPIKey("eyJhbGciOiJIUzI1NiJ9.e30.c2ln"))
	assert.False(t, model.IsAPIKey("BDK_Zm9vYmFy"))
}
