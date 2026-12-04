package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	countEnvironmentDeploymentsQuery = `
		SELECT
			COUNT(*)
		FROM
			deployments d
			JOIN participants p ON p.id = d.participant_id
		WHERE
			d.environment_id = $1
			AND strpos(p.name, $2) > 0
	`

	listEnvironmentDeploymentsQuery = `
		SELECT
			d.id, p.id, p.name, d.version, d.rollback, d.deployed_at
		FROM
			deployments d
			JOIN participants p ON p.id = d.participant_id
		WHERE
			d.environment_id = $1
			AND strpos(p.name, $2) > 0
		ORDER BY
			d.deployed_at DESC, d.id DESC
		LIMIT $3 OFFSET $4
	`
)

type EnvironmentDeploymentsRepository struct {
	pool *pgxpool.Pool
}

func NewEnvironmentDeploymentsRepository(pool *pgxpool.Pool) *EnvironmentDeploymentsRepository {
	return &EnvironmentDeploymentsRepository{pool: pool}
}

func (this *EnvironmentDeploymentsRepository) List(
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

	if err := tx.QueryRow(ctx, countEnvironmentDeploymentsQuery, environmentID, name).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting environment deployments: %w", err))
	}

	rows, err := tx.Query(ctx, listEnvironmentDeploymentsQuery, environmentID, name, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing environment deployments: %w", err))
	}

	deployments, err = pgx.AppendRows(make([]model.Deployment, 0), rows, func(row pgx.CollectableRow) (model.Deployment, error) {
		deployment := model.Deployment{Participant: &model.Participant{}}
		err := row.Scan(
			&deployment.ID,
			&deployment.Participant.ID,
			&deployment.Participant.Name,
			&deployment.Version,
			&deployment.Rollback,
			&deployment.DeployedAt,
		)

		return deployment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning environment deployments: %w", err))
	}

	return deployments, total
}
