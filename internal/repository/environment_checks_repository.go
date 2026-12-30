package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	countEnvironmentChecksQuery = `
		SELECT
			COUNT(*)
		FROM
			compatibility_checks
		WHERE
			environment_id = $1
			AND (NOT $2 OR NOT deployable)
			AND strpos(participant_name, $3) > 0
	`

	listEnvironmentChecksQuery = `
		SELECT
			c.id, c.participant_id, c.participant_name, p.name, c.version, c.contract_version_id, c.environment_id, c.environment_name, e.name,
			c.deployable, c.created_at
		FROM
			compatibility_checks c
			LEFT JOIN participants p ON p.id = c.participant_id
			LEFT JOIN environments e ON e.id = c.environment_id
		WHERE
			c.environment_id = $1
			AND (NOT $2 OR NOT c.deployable)
			AND strpos(c.participant_name, $3) > 0
		ORDER BY
			c.created_at DESC, c.id DESC
		LIMIT $4 OFFSET $5
	`
)

type EnvironmentChecksRepository struct {
	databases Databases
}

func NewEnvironmentChecksRepository(databases Databases) *EnvironmentChecksRepository {
	return &EnvironmentChecksRepository{databases: databases}
}

func (this *EnvironmentChecksRepository) ListChecks(
	ctx context.Context,
	environmentID int64,
	blocked bool,
	name string,
	limit, offset int,
) (checks []model.CompatibilityCheck, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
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
				&check.Participant.ID,
				&check.Participant.Name,
				&check.Participant.CurrentName,
				&check.Version,
				&check.PublicationID,
				&check.Environment.ID,
				&check.Environment.Name,
				&check.Environment.CurrentName,
				&check.Deployable,
				&check.CreatedAt,
			)

			return check, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning environment checks: %w", err))
		}

		return true
	})

	return checks, total
}
