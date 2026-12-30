package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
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
	`

	listEnvironmentRunningPageQuery = listEnvironmentRunningQuery + `
		LIMIT $3 OFFSET $4
	`
)

type EnvironmentPageRepository struct {
	databases Databases
}

func NewEnvironmentPageRepository(databases Databases) *EnvironmentPageRepository {
	return &EnvironmentPageRepository{databases: databases}
}

func (this *EnvironmentPageRepository) ListRunning(
	ctx context.Context,
	environmentID int64,
	name string,
	limit, offset int,
) (running []model.RunningParticipant, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countEnvironmentRunningQuery, environmentID, name).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting environment running participants: %w", err))
		}

		rows, err := tx.Query(ctx, listEnvironmentRunningPageQuery, environmentID, name, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing environment running participants: %w", err))
		}

		running = collectRunningParticipants(rows)

		return true
	})

	return running, total
}

// ListEveryRunning has everything that runs in the environment, without pages.
func (this *EnvironmentPageRepository) ListEveryRunning(ctx context.Context, environmentID int64) []model.RunningParticipant {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listEnvironmentRunningQuery, environmentID, "")
	if err != nil {
		panic(fmt.Errorf("error listing every environment running participant: %w", err))
	}

	return collectRunningParticipants(rows)
}

func collectRunningParticipants(rows pgx.Rows) []model.RunningParticipant {
	running, err := pgx.AppendRows(make([]model.RunningParticipant, 0), rows, func(row pgx.CollectableRow) (model.RunningParticipant, error) {
		var participant model.RunningParticipant
		err := row.Scan(&participant.Participant.ID, &participant.Participant.Name, &participant.Version, &participant.DeployedAt)

		return participant, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning environment running participants: %w", err))
	}

	return running
}
