package model_test

import (
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/stretchr/testify/assert"
)

var sessionStart = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

func TestSession_IsExpiredAt_NotWhileSeenWithinTheIdleLimit(t *testing.T) {
	session := &model.Session{CreatedAt: sessionStart, LastSeenAt: sessionStart}

	assert.False(t, session.IsExpiredAt(sessionStart.Add(8*time.Hour-time.Second)))
}

func TestSession_IsExpiredAt_AfterEightIdleHours(t *testing.T) {
	session := &model.Session{CreatedAt: sessionStart, LastSeenAt: sessionStart}

	assert.True(t, session.IsExpiredAt(sessionStart.Add(8*time.Hour)))
}

func TestSession_IsExpiredAt_NotBeforeSevenDaysWhenSeenRecently(t *testing.T) {
	now := sessionStart.Add(7*24*time.Hour - time.Second)
	session := &model.Session{CreatedAt: sessionStart, LastSeenAt: now.Add(-time.Minute)}

	assert.False(t, session.IsExpiredAt(now))
}

func TestSession_IsExpiredAt_AfterSevenDaysEvenWhenSeenRecently(t *testing.T) {
	now := sessionStart.Add(7 * 24 * time.Hour)
	session := &model.Session{CreatedAt: sessionStart, LastSeenAt: now.Add(-time.Minute)}

	assert.True(t, session.IsExpiredAt(now))
}
