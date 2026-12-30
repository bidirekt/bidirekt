package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const (
	countParticipantDeploymentsQuery = `
		SELECT COUNT(*)
		FROM deployments
		WHERE participant_id = $1 AND ($2::bigint IS NULL OR environment_id = $2)
	`

	listParticipantDeploymentsQuery = `
		SELECT d.id, d.version, e.id, e.name, d.rollback, d.deployed_at
		FROM deployments d
		JOIN environments e ON e.id = d.environment_id
		WHERE d.participant_id = $1 AND ($2::bigint IS NULL OR d.environment_id = $2)
		ORDER BY d.deployed_at DESC, d.id DESC
		LIMIT $3 OFFSET $4
	`
)

type ParticipantDeploymentsRepository struct {
	databases Databases
}

func NewParticipantDeploymentsRepository(databases Databases) *ParticipantDeploymentsRepository {
	return &ParticipantDeploymentsRepository{databases: databases}
}

func (this *ParticipantDeploymentsRepository) List(
	ctx context.Context,
	participantID int64,
	environmentID null.Int,
	limit, offset int,
) (deployments []model.Deployment, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countParticipantDeploymentsQuery, participantID, environmentID).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting participant deployments: %w", err))
		}

		rows, err := tx.Query(ctx, listParticipantDeploymentsQuery, participantID, environmentID, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing participant deployments: %w", err))
		}

		deployments, err = pgx.AppendRows(make([]model.Deployment, 0), rows, func(row pgx.CollectableRow) (model.Deployment, error) {
			deployment := model.Deployment{Environment: &model.Environment{}}
			err := row.Scan(
				&deployment.ID,
				&deployment.Version,
				&deployment.Environment.ID,
				&deployment.Environment.Name,
				&deployment.Rollback,
				&deployment.DeployedAt,
			)

			return deployment, err
		})
		if err != nil {
			panic(fmt.Errorf("error listing participant deployments: %w", err))
		}

		return true
	})

	return deployments, total
}
