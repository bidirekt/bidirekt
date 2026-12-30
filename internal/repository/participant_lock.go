package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type participantLockStrength string

const (
	// participantForNoKeyUpdate leaves foreign-key checks on the participant free to go on.
	participantForNoKeyUpdate participantLockStrength = "FOR NO KEY UPDATE"
	participantForUpdate      participantLockStrength = "FOR UPDATE"
)

const lockParticipantQuery = `
	SELECT name FROM participants WHERE id = $1
`

// lockParticipant answers the name the participant has once it is locked, that a rename may have changed since it was read.
func lockParticipant(ctx context.Context, tx pgx.Tx, participantID int64, strength participantLockStrength) (name string, exists bool) {
	err := tx.QueryRow(ctx, lockParticipantQuery+string(strength), participantID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}

	if err != nil {
		panic(fmt.Errorf("error locking participant: %w", err))
	}

	return name, true
}
