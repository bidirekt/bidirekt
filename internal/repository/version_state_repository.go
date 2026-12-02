package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const listNewestVersionStatesQuery = `
	SELECT
		p.id, p.name, lv.version, e.id, e.name,
		cd.participant_id IS NOT NULL,
		lc.id, lc.deployable, lc.created_at,
		EXISTS (
			SELECT 1 FROM deployments d
			WHERE d.participant_id = p.id AND d.environment_id = e.id AND d.version = lv.version
		)
	FROM
		latest_contract_versions lv
		JOIN participants p ON p.id = lv.participant_id
		CROSS JOIN environments e
		LEFT JOIN current_deployments cd
			ON cd.participant_id = p.id AND cd.environment_id = e.id AND cd.version = lv.version
		LEFT JOIN LATERAL (
			SELECT c.id, c.deployable, c.created_at
			FROM compatibility_checks c
			WHERE c.participant_id = p.id AND c.environment_id = e.id AND c.version = lv.version
			ORDER BY c.id DESC
			LIMIT 1
		) lc ON true
	ORDER BY
		p.name COLLATE "C", e.position
`

type VersionStateRepository struct {
	pool *pgxpool.Pool
}

func NewVersionStateRepository(pool *pgxpool.Pool) *VersionStateRepository {
	return &VersionStateRepository{pool: pool}
}

func (this *VersionStateRepository) ListNewestVersionStates(ctx context.Context) []model.VersionState {
	rows, err := this.pool.Query(ctx, listNewestVersionStatesQuery)
	if err != nil {
		panic(fmt.Errorf("error listing newest version states: %w", err))
	}

	states, err := pgx.AppendRows(make([]model.VersionState, 0), rows, func(row pgx.CollectableRow) (model.VersionState, error) {
		var (
			state           model.VersionState
			checkID         null.Int
			checkDeployable null.Bool
			checkCreatedAt  null.Time
		)
		err := row.Scan(
			&state.Participant.ID,
			&state.Participant.Name,
			&state.Version,
			&state.Environment.ID,
			&state.Environment.Name,
			&state.Running,
			&checkID,
			&checkDeployable,
			&checkCreatedAt,
			&state.RanBefore,
		)
		if checkID.Valid {
			state.LatestCheck = &model.StateCheck{ID: checkID.Int64, Deployable: checkDeployable.Bool, CreatedAt: checkCreatedAt.Time}
		}

		return state, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning newest version states: %w", err))
	}

	return states
}
