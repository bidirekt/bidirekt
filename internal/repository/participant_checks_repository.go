package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	countParticipantChecksQuery = `
		SELECT
			COUNT(*)
		FROM
			compatibility_checks
		WHERE
			participant_id = $1
			AND (NOT $2 OR NOT deployable)
	`

	listParticipantChecksQuery = `
		SELECT
			c.id, c.participant_id, p.name, c.contract_id, c.version, c.environment_id,
			COALESCE(c.environment_name, e.name), c.deployable, c.report, c.created_at
		FROM
			compatibility_checks c
			JOIN participants p ON p.id = c.participant_id
			JOIN environments e ON e.id = c.environment_id
		WHERE
			c.participant_id = $1
			AND (NOT $2 OR NOT c.deployable)
		ORDER BY
			c.created_at DESC, c.id DESC
		LIMIT $3 OFFSET $4
	`
)

type ParticipantChecksRepository struct {
	databases Databases
}

func NewParticipantChecksRepository(databases Databases) *ParticipantChecksRepository {
	return &ParticipantChecksRepository{databases: databases}
}

func (this *ParticipantChecksRepository) ListChecks(
	ctx context.Context,
	participantID int64,
	blocked bool,
	limit, offset int,
) (checks []model.CompatibilityCheck, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countParticipantChecksQuery, participantID, blocked).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting participant checks: %w", err))
		}

		rows, err := tx.Query(ctx, listParticipantChecksQuery, participantID, blocked, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing participant checks: %w", err))
		}

		checks = collectCompatibilityChecks(rows)

		return true
	})

	return checks, total
}
