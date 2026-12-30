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
	SELECT 1 FROM participants WHERE id = $1
`

func lockParticipant(ctx context.Context, tx pgx.Tx, participantID int64, strength participantLockStrength) (exists bool) {
	var one int

	err := tx.QueryRow(ctx, lockParticipantQuery+string(strength), participantID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}

	if err != nil {
		panic(fmt.Errorf("error locking participant: %w", err))
	}

	return true
}
