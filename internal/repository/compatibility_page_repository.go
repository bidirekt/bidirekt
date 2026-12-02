package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	listCompatibilityEnvironmentsQuery = `
		SELECT
			id, name
		FROM
			environments
		ORDER BY
			position
	`

	listCompatibilityChecksQuery = `
		SELECT
			c.id, c.participant_id, p.name, c.contract_id, c.version, c.environment_id,
			COALESCE(c.environment_name, e.name), c.deployable, c.report, c.created_at
		FROM
			compatibility_checks c
			JOIN participants p ON p.id = c.participant_id
			JOIN environments e ON e.id = c.environment_id
		WHERE
			c.id = ANY($1)
	`
)

type CompatibilityPageRepository struct {
	pool *pgxpool.Pool
}

func NewCompatibilityPageRepository(pool *pgxpool.Pool) *CompatibilityPageRepository {
	return &CompatibilityPageRepository{pool: pool}
}

func (this *CompatibilityPageRepository) ListEnvironments(ctx context.Context) []model.Environment {
	rows, err := this.pool.Query(ctx, listCompatibilityEnvironmentsQuery)
	if err != nil {
		panic(fmt.Errorf("error listing compatibility environments: %w", err))
	}

	environments, err := pgx.AppendRows(make([]model.Environment, 0), rows, func(row pgx.CollectableRow) (model.Environment, error) {
		var environment model.Environment
		err := row.Scan(&environment.ID, &environment.Name)
		return environment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning compatibility environments: %w", err))
	}

	return environments
}

func (this *CompatibilityPageRepository) ListChecks(ctx context.Context, checkIDs []int64) []model.CompatibilityCheck {
	rows, err := this.pool.Query(ctx, listCompatibilityChecksQuery, checkIDs)
	if err != nil {
		panic(fmt.Errorf("error listing compatibility checks: %w", err))
	}

	checks, err := pgx.AppendRows(make([]model.CompatibilityCheck, 0), rows, func(row pgx.CollectableRow) (model.CompatibilityCheck, error) {
		var check model.CompatibilityCheck
		err := row.Scan(
			&check.ID,
			&check.ParticipantID,
			&check.ParticipantName,
			&check.ContractID,
			&check.Version,
			&check.EnvironmentID,
			&check.EnvironmentName,
			&check.Deployable,
			&check.Report,
			&check.CreatedAt,
		)

		return check, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning compatibility checks: %w", err))
	}

	return checks
}
