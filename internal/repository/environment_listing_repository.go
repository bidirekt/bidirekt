package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const (
	countEnvironmentListingsQuery = `
		SELECT
			COUNT(*)
		FROM
			environments
	`

	listEnvironmentListingsQuery = `
		SELECT
			e.id,
			e.name,
			(SELECT COUNT(*) FROM current_deployments c WHERE c.environment_id = e.id),
			d.participant_id,
			d.participant_name,
			p.name,
			d.deployed_at
		FROM
			environments e
			LEFT JOIN LATERAL (
				SELECT
					participant_id, participant_name, deployed_at
				FROM
					deployments
				WHERE
					environment_id = e.id
				ORDER BY
					deployed_at DESC, id DESC
				LIMIT 1
			) d ON true
			LEFT JOIN participants p ON p.id = d.participant_id
		ORDER BY
			e.position
		LIMIT $1 OFFSET $2
	`
)

type EnvironmentListingRepository struct {
	databases Databases
}

func NewEnvironmentListingRepository(databases Databases) *EnvironmentListingRepository {
	return &EnvironmentListingRepository{databases: databases}
}

func (this *EnvironmentListingRepository) List(ctx context.Context, limit, offset int) (environments []*model.EnvironmentListing, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countEnvironmentListingsQuery).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting environments: %w", err))
		}

		rows, err := tx.Query(ctx, listEnvironmentListingsQuery, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing environments: %w", err))
		}

		environments, err = pgx.AppendRows(make([]*model.EnvironmentListing, 0), rows, func(row pgx.CollectableRow) (*model.EnvironmentListing, error) {
			var (
				environment     = &model.EnvironmentListing{}
				participant     model.HistoryParticipant
				participantName null.String
				deployedAt      null.Time
			)
			if err := row.Scan(
				&environment.ID,
				&environment.Name,
				&environment.Running,
				&participant.ID,
				&participantName,
				&participant.CurrentName,
				&deployedAt,
			); err != nil {
				return environment, err
			}

			if deployedAt.Valid {
				participant.Name = participantName.String
				environment.LastDeployment = &model.Deployment{Participant: participant, DeployedAt: deployedAt.Time}
			}

			return environment, nil
		})
		if err != nil {
			panic(fmt.Errorf("error listing environments: %w", err))
		}

		return true
	})

	return environments, total
}
