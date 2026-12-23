package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	userCreatedEvent      = "user_created"
	userInvitedEvent      = "user_invited"
	userEmailChangedEvent = "user_email_changed"
	userDeactivatedEvent  = "user_deactivated"
	userReactivatedEvent  = "user_reactivated"

	inviteEmailRequestedEvent   = "invite_email_requested"
	passwordResetRequestedEvent = "password_reset_requested"
)

// accountReadyEmailDelay gives the admin time to set the password in the browser: that deletes the link, and an event
// whose link is gone sends no email.
const accountReadyEmailDelay = 2 * time.Minute

const insertOutboxEventQuery = `
	INSERT INTO outbox_events
		(type, payload, next_attempt_at)
	VALUES
		($1, $2, now() + NULLIF($3::interval, interval '0'))
`

type userEventPayload struct {
	UserUUID string `json:"userUuid"`
	Email    string `json:"email"`
}

type userCreatedEventPayload struct {
	UserUUID   string           `json:"userUuid"`
	Email      string           `json:"email"`
	Permission model.Permission `json:"permission"`
}

type InviteKind string

const (
	InviteKindInvite       InviteKind = "invite"
	InviteKindAccountReady InviteKind = "account_ready"
)

type inviteEmailRequestedEventPayload struct {
	UserUUID string     `json:"userUuid"`
	Email    string     `json:"email"`
	LinkID   int64      `json:"linkId"`
	Kind     InviteKind `json:"kind"`
}

type userEmailChangedEventPayload struct {
	UserUUID      string `json:"userUuid"`
	Email         string `json:"email"`
	PreviousEmail string `json:"previousEmail"`
}

type passwordResetRequestedEventPayload struct {
	UserUUID string            `json:"userUuid"`
	Email    string            `json:"email"`
	LinkID   int64             `json:"linkId"`
	Purpose  model.LinkPurpose `json:"purpose"`
}

func insertOutboxEvent(ctx context.Context, tx pgx.Tx, eventType string, payload any) {
	insertDelayedOutboxEvent(ctx, tx, eventType, payload, 0)
}

func insertDelayedOutboxEvent(ctx context.Context, tx pgx.Tx, eventType string, payload any, delay time.Duration) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		panic(fmt.Errorf("error encoding %s event: %w", eventType, err))
	}

	if _, err := tx.Exec(ctx, insertOutboxEventQuery, eventType, encoded, delay); err != nil {
		panic(fmt.Errorf("error inserting %s event: %w", eventType, err))
	}
}
