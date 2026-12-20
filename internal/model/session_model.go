package model

import "time"

const (
	SessionIdleLimit     = 8 * time.Hour
	SessionAbsoluteLimit = 7 * 24 * time.Hour
)

type SessionKind string

const (
	SessionPage    SessionKind = "page"
	SessionRefresh SessionKind = "refresh"
)

type Session struct {
	IDHash     []byte
	UserID     int64
	CSRFToken  string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

func (this *Session) IsExpiredAt(now time.Time) bool {
	return now.Sub(this.LastSeenAt) >= SessionIdleLimit || now.Sub(this.CreatedAt) >= SessionAbsoluteLimit
}
