package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

func versionStatesQuery(versions, environments string) string {
	return `
	SELECT
		p.id, p.name, v.version, e.id, e.name,
		cd.version, cd.deployed_at,
		lc.id, lc.deployable, lc.created_at,
		EXISTS (
			SELECT 1 FROM deployments d
			WHERE d.participant_id = p.id AND d.environment_id = e.id AND d.version = v.version
		),
		p.decommissioned OR dc.id IS NOT NULL,
		dc.id IS NULL AND EXISTS (
			SELECT 1 FROM deployments d WHERE d.participant_id = p.id AND d.environment_id = e.id
		)
	FROM
		` + versions + ` v
		JOIN participants p ON p.id = v.participant_id
		CROSS JOIN ` + environments + ` e
		LEFT JOIN current_deployments cd
			ON cd.participant_id = p.id AND cd.environment_id = e.id
		LEFT JOIN decommissions dc
			ON dc.participant_id = p.id AND dc.environment_id = e.id
		LEFT JOIN LATERAL (
			SELECT c.id, c.deployable, c.created_at
			FROM compatibility_checks c
			WHERE c.participant_id = p.id AND c.environment_id = e.id AND c.version = v.version
			ORDER BY c.id DESC
			LIMIT 1
		) lc ON true
	ORDER BY
		p.name COLLATE "C", e.position
`
}

var (
	listNewestVersionStatesQuery = versionStatesQuery("latest_contract_versions", "environments")

	listNewestVersionStatesInQuery = versionStatesQuery("latest_contract_versions", "(SELECT * FROM environments WHERE id = $1)")

	listVersionStatesQuery = versionStatesQuery("(SELECT participant_id, version FROM contract_versions WHERE participant_id = $1 AND version = $2)", "environments")
)

type VersionStateRepository struct {
	databases Databases
}

func NewVersionStateRepository(databases Databases) *VersionStateRepository {
	return &VersionStateRepository{databases: databases}
}

func (this *VersionStateRepository) ListNewestVersionStates(ctx context.Context) []model.VersionState {
	return this.listVersionStates(ctx, listNewestVersionStatesQuery)
}

func (this *VersionStateRepository) ListNewestVersionStatesIn(ctx context.Context, environmentID int64) []model.VersionState {
	return this.listVersionStates(ctx, listNewestVersionStatesInQuery, environmentID)
}

func (this *VersionStateRepository) ListVersionStates(ctx context.Context, participantID int64, version string) []model.VersionState {
	return this.listVersionStates(ctx, listVersionStatesQuery, participantID, version)
}

func (this *VersionStateRepository) listVersionStates(ctx context.Context, query string, arguments ...any) []model.VersionState {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, query, arguments...)
	if err != nil {
		panic(fmt.Errorf("error listing version states: %w", err))
	}

	states, err := pgx.AppendRows(make([]model.VersionState, 0), rows, func(row pgx.CollectableRow) (model.VersionState, error) {
		var (
			state           model.VersionState
			checkID         null.Int
			checkDeployable null.Bool
			checkCreatedAt  null.Time
			runningVersion  null.String
			deployedAt      null.Time
		)
		err := row.Scan(
			&state.Participant.ID,
			&state.Participant.Name,
			&state.Version,
			&state.Environment.ID,
			&state.Environment.Name,
			&runningVersion,
			&deployedAt,
			&checkID,
			&checkDeployable,
			&checkCreatedAt,
			&state.RanBefore,
			&state.Decommissioned,
			&state.CanDecommission,
		)
		state.RunningVersion = runningVersion.String
		state.Running = runningVersion.Valid && runningVersion.String == state.Version
		if state.Running {
			state.DeployedAt = deployedAt.Time
		}
		if checkID.Valid {
			state.LatestCheck = &model.StateCheck{ID: checkID.Int64, Deployable: checkDeployable.Bool, CreatedAt: checkCreatedAt.Time}
		}

		return state, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning version states: %w", err))
	}

	return states
}
