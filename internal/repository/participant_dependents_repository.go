package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const listDependentsQuery = `
	WITH callers AS (
		SELECT DISTINCT contract_id FROM declared_providers WHERE provider = $2 AND participant_id <> $1
	), dependents AS (
		SELECT cd.participant_id, cd.environment_id, false AS newest_published
		FROM current_deployments cd
		JOIN callers ON callers.contract_id = cd.contract_id
		UNION ALL
		SELECT l.participant_id, NULL, true
		FROM active_contract_versions l
		JOIN callers ON callers.contract_id = l.contract_id
	)
	SELECT
		p.name,
		COALESCE(array_agg(e.name ORDER BY e.position) FILTER (WHERE e.id IS NOT NULL), '{}'),
		bool_or(dependents.newest_published)
	FROM
		dependents
		JOIN participants p ON p.id = dependents.participant_id
		LEFT JOIN environments e ON e.id = dependents.environment_id
	GROUP BY
		p.name
	ORDER BY
		p.name COLLATE "C"
`

type ParticipantDependentsRepository struct {
	databases Databases
}

func NewParticipantDependentsRepository(databases Databases) *ParticipantDependentsRepository {
	return &ParticipantDependentsRepository{databases: databases}
}

// ListDependents lists the other participants that name it as a provider in a running or in their newest version. The
// newest version of one decommissioned everywhere does not count.
func (this *ParticipantDependentsRepository) ListDependents(ctx context.Context, participant *model.Participant) []model.ParticipantDependent {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listDependentsQuery, participant.ID, participant.Name)
	if err != nil {
		panic(fmt.Errorf("error listing dependents: %w", err))
	}

	dependents, err := pgx.AppendRows(make([]model.ParticipantDependent, 0), rows, func(row pgx.CollectableRow) (model.ParticipantDependent, error) {
		var dependent model.ParticipantDependent
		err := row.Scan(&dependent.Name, &dependent.Environments, &dependent.NewestPublished)

		return dependent, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning dependents: %w", err))
	}

	return dependents
}
