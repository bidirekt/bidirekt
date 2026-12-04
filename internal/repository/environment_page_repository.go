package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	countEnvironmentRunningQuery = `
		SELECT
			COUNT(*)
		FROM
			current_deployments cd
			JOIN participants p ON p.id = cd.participant_id
		WHERE
			cd.environment_id = $1
			AND strpos(p.name, $2) > 0
	`

	listEnvironmentRunningQuery = `
		SELECT
			p.id, p.name, cd.version, cd.deployed_at
		FROM
			current_deployments cd
			JOIN participants p ON p.id = cd.participant_id
		WHERE
			cd.environment_id = $1
			AND strpos(p.name, $2) > 0
		ORDER BY
			p.name COLLATE "C"
		LIMIT $3 OFFSET $4
	`
)

type EnvironmentPageRepository struct {
	pool *pgxpool.Pool
}

func NewEnvironmentPageRepository(pool *pgxpool.Pool) *EnvironmentPageRepository {
	return &EnvironmentPageRepository{pool: pool}
}

func (this *EnvironmentPageRepository) ListRunning(
	ctx context.Context,
	environmentID int64,
	name string,
	limit, offset int,
) (deployments []model.Deployment, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countEnvironmentRunningQuery, environmentID, name).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting environment running participants: %w", err))
	}

	rows, err := tx.Query(ctx, listEnvironmentRunningQuery, environmentID, name, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing environment running participants: %w", err))
	}

	deployments, err = pgx.AppendRows(make([]model.Deployment, 0), rows, func(row pgx.CollectableRow) (model.Deployment, error) {
		deployment := model.Deployment{Participant: &model.Participant{}}
		err := row.Scan(&deployment.Participant.ID, &deployment.Participant.Name, &deployment.Version, &deployment.DeployedAt)

		return deployment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning environment running participants: %w", err))
	}

	return deployments, total
}
