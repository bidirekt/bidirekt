package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	countEnvironmentChecksQuery = `
		SELECT
			COUNT(*)
		FROM
			compatibility_checks c
			JOIN participants p ON p.id = c.participant_id
		WHERE
			c.environment_id = $1
			AND (NOT $2 OR NOT c.deployable)
			AND strpos(p.name, $3) > 0
	`

	listEnvironmentChecksQuery = `
		SELECT
			c.id, c.participant_id, p.name, c.version, c.environment_id, c.deployable, c.created_at
		FROM
			compatibility_checks c
			JOIN participants p ON p.id = c.participant_id
		WHERE
			c.environment_id = $1
			AND (NOT $2 OR NOT c.deployable)
			AND strpos(p.name, $3) > 0
		ORDER BY
			c.created_at DESC, c.id DESC
		LIMIT $4 OFFSET $5
	`
)

type EnvironmentChecksRepository struct {
	pool *pgxpool.Pool
}

func NewEnvironmentChecksRepository(pool *pgxpool.Pool) *EnvironmentChecksRepository {
	return &EnvironmentChecksRepository{pool: pool}
}

func (this *EnvironmentChecksRepository) ListChecks(
	ctx context.Context,
	environmentID int64,
	blocked bool,
	name string,
	limit, offset int,
) (checks []model.CompatibilityCheck, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countEnvironmentChecksQuery, environmentID, blocked, name).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting environment checks: %w", err))
	}

	rows, err := tx.Query(ctx, listEnvironmentChecksQuery, environmentID, blocked, name, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing environment checks: %w", err))
	}

	checks, err = pgx.AppendRows(make([]model.CompatibilityCheck, 0), rows, func(row pgx.CollectableRow) (model.CompatibilityCheck, error) {
		var check model.CompatibilityCheck
		err := row.Scan(
			&check.ID,
			&check.ParticipantID,
			&check.ParticipantName,
			&check.Version,
			&check.EnvironmentID,
			&check.Deployable,
			&check.CreatedAt,
		)

		return check, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning environment checks: %w", err))
	}

	return checks, total
}
