package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	countEnvironmentDeploymentsQuery = `
		SELECT
			COUNT(*)
		FROM
			deployments
		WHERE
			environment_id = $1
			AND strpos(participant_name, $2) > 0
	`

	listEnvironmentDeploymentsQuery = `
		SELECT
			d.id, d.participant_id, d.participant_name, p.name, d.version, d.contract_version_id, d.environment_id, d.environment_name, e.name,
			d.rollback, d.deployed_at
		FROM
			deployments d
			LEFT JOIN participants p ON p.id = d.participant_id
			LEFT JOIN environments e ON e.id = d.environment_id
		WHERE
			d.environment_id = $1
			AND strpos(d.participant_name, $2) > 0
		ORDER BY
			d.deployed_at DESC, d.id DESC
		LIMIT $3 OFFSET $4
	`
)

type EnvironmentDeploymentsRepository struct {
	databases Databases
}

func NewEnvironmentDeploymentsRepository(databases Databases) *EnvironmentDeploymentsRepository {
	return &EnvironmentDeploymentsRepository{databases: databases}
}

func (this *EnvironmentDeploymentsRepository) List(
	ctx context.Context,
	environmentID int64,
	name string,
	limit, offset int,
) (deployments []model.Deployment, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countEnvironmentDeploymentsQuery, environmentID, name).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting environment deployments: %w", err))
		}

		rows, err := tx.Query(ctx, listEnvironmentDeploymentsQuery, environmentID, name, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing environment deployments: %w", err))
		}

		deployments, err = pgx.AppendRows(make([]model.Deployment, 0), rows, func(row pgx.CollectableRow) (model.Deployment, error) {
			var deployment model.Deployment
			err := row.Scan(
				&deployment.ID,
				&deployment.Participant.ID,
				&deployment.Participant.Name,
				&deployment.Participant.CurrentName,
				&deployment.Version,
				&deployment.PublicationID,
				&deployment.Environment.ID,
				&deployment.Environment.Name,
				&deployment.Environment.CurrentName,
				&deployment.Rollback,
				&deployment.DeployedAt,
			)

			return deployment, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning environment deployments: %w", err))
		}

		return true
	})

	return deployments, total
}
