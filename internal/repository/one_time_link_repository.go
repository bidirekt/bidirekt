package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	lockLinkUserQuery = `
		SELECT
			uuid, email, active, password_hash IS NOT NULL
		FROM
			users
		WHERE
			id = $1
		FOR UPDATE
	`

	deleteOpenLinkQuery = `
		WITH deleted AS (
			DELETE FROM one_time_links
			WHERE
				user_id = $1 AND used_at IS NULL
			RETURNING expires_at
		)
		SELECT
			COALESCE(bool_or(expires_at > now()), false)
		FROM
			deleted
	`

	insertLinkQuery = `
		INSERT INTO one_time_links
			(token_hash, user_id, purpose, expires_at)
		VALUES
			($1, $2, $3, $4)
		RETURNING id, expires_at
	`

	findUsableLinkQuery = `
		SELECT
			l.id, l.token_hash, l.user_id, l.purpose, l.expires_at, l.used_at,
			u.id, u.uuid, u.email, u.permission, u.password_hash, u.active, u.created_at, u.updated_at
		FROM
			one_time_links l
		JOIN
			users u ON u.id = l.user_id
		WHERE
			l.token_hash = $1
			AND l.used_at IS NULL
			AND l.expires_at > now()
			AND u.active
	`

	reissueLinkTokenQuery = `
		UPDATE one_time_links
		SET
			token_hash = $2
		WHERE
			id = $1
			AND used_at IS NULL
			AND expires_at > now()
	`

	deleteUsedAndExpiredLinksQuery = `
		DELETE FROM one_time_links
		WHERE
			used_at IS NOT NULL OR expires_at <= now()
	`
)

type OneTimeLinkRepository struct {
	databases Databases
}

func NewOneTimeLinkRepository(databases Databases) *OneTimeLinkRepository {
	return &OneTimeLinkRepository{databases: databases}
}

// ReplaceOpen sets link.Purpose (invite for a user without a password, reset otherwise) and link.ID and link.ExpiresAt to the stored values.
func (this *OneTimeLinkRepository) ReplaceOpen(ctx context.Context, link *model.OneTimeLink) ReplaceOpenLinkResult {
	return this.replaceOpen(ctx, link, false)
}

// ReplaceOpenForPasswordReset does what ReplaceOpen does and records the password_reset_requested event with the new link.
func (this *OneTimeLinkRepository) ReplaceOpenForPasswordReset(ctx context.Context, link *model.OneTimeLink) ReplaceOpenLinkResult {
	return this.replaceOpen(ctx, link, true)
}

func (this *OneTimeLinkRepository) replaceOpen(ctx context.Context, link *model.OneTimeLink, recordsResetRequest bool) ReplaceOpenLinkResult {
	result := ReplaceOpenLinkResult{Outcome: LinkUserNotFound}

	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		// Locking the user serializes two concurrent replacements, which would otherwise both delete
		// the same open link and then clash on the one-open-link-per-user index, and keeps the state
		// read here, which decides the purpose, unchanged until the new link is committed.
		var userUUID string
		var active, hasPassword bool
		err := tx.QueryRow(ctx, lockLinkUserQuery, link.UserID).Scan(&userUUID, &result.Email, &active, &hasPassword)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error locking link user: %w", err))
		}

		if !active {
			result.Outcome = LinkUserDeactivated
			return false
		}

		link.Purpose = model.LinkPurposeReset
		if !hasPassword {
			link.Purpose = model.LinkPurposeInvite
		}

		if err := tx.QueryRow(ctx, deleteOpenLinkQuery, link.UserID).Scan(&result.ReplacedUsable); err != nil {
			panic(fmt.Errorf("error deleting open link: %w", err))
		}

		if err := tx.QueryRow(ctx, insertLinkQuery, link.TokenHash, link.UserID, link.Purpose, link.ExpiresAt).Scan(&link.ID, &link.ExpiresAt); err != nil {
			panic(fmt.Errorf("error inserting link: %w", err))
		}

		if recordsResetRequest {
			insertOutboxEvent(ctx, tx, passwordResetRequestedEvent, passwordResetRequestedEventPayload{
				UserUUID: userUUID,
				Email:    result.Email,
				LinkID:   link.ID,
				Purpose:  link.Purpose,
			})
		}

		result.Outcome = OpenLinkReplaced

		return true
	})

	return result
}

func (this *OneTimeLinkRepository) FindUsable(ctx context.Context, tokenHash []byte) (*model.OneTimeLink, *model.User, bool) {
	link := &model.OneTimeLink{}
	user := &model.User{}

	targets := []any{
		&link.ID,
		&link.TokenHash,
		&link.UserID,
		&link.Purpose,
		&link.ExpiresAt,
		&link.UsedAt,
	}

	err := PoolOf(ctx, this.databases).QueryRow(ctx, findUsableLinkQuery, tokenHash).Scan(append(targets, userScanTargets(user)...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, false
	}

	if err != nil {
		panic(fmt.Errorf("error finding usable link: %w", err))
	}

	return link, user, true
}

func (this *OneTimeLinkRepository) ReissueToken(ctx context.Context, id int64, tokenHash []byte) (reissued bool) {
	tag, err := PoolOf(ctx, this.databases).Exec(ctx, reissueLinkTokenQuery, id, tokenHash)
	if err != nil {
		panic(fmt.Errorf("error reissuing link token: %w", err))
	}

	return tag.RowsAffected() == 1
}

func (this *OneTimeLinkRepository) DeleteUsedAndExpired(ctx context.Context) {
	if _, err := PoolOf(ctx, this.databases).Exec(ctx, deleteUsedAndExpiredLinksQuery); err != nil {
		panic(fmt.Errorf("error deleting used and expired links: %w", err))
	}
}
