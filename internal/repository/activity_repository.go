package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const (
	activityEventsQuery = `
		SELECT
			'deployment' AS kind, d.id, d.deployed_at AS at, d.participant_id, d.participant_name, d.version, d.contract_version_id,
			d.environment_id, d.environment_name, false AS deployable, d.rollback AS rolled_back
		FROM
			deployments d
		WHERE
			$1
			AND ($4::bigint IS NULL OR d.environment_id = $4)
		UNION ALL
		SELECT
			'check', c.id, c.created_at, c.participant_id, c.participant_name, c.version, c.contract_version_id,
			c.environment_id, c.environment_name, c.deployable, false
		FROM
			compatibility_checks c
		WHERE
			$2
			AND (NOT $3 OR NOT c.deployable)
			AND ($4::bigint IS NULL OR c.environment_id = $4)
	`

	countActivityQuery = `
		SELECT
			COUNT(*)
		FROM
			(` + activityEventsQuery + `) a
		WHERE
			strpos(a.participant_name, $5) > 0
	`

	listActivityQuery = `
		SELECT
			a.kind, a.id, a.at, a.participant_id, a.participant_name, p.name, a.version, a.contract_version_id,
			a.environment_id, a.environment_name, e.name, a.deployable, a.rolled_back
		FROM
			(` + activityEventsQuery + `) a
			LEFT JOIN participants p ON p.id = a.participant_id
			LEFT JOIN environments e ON e.id = a.environment_id
		WHERE
			strpos(a.participant_name, $5) > 0
		ORDER BY
			a.at DESC, a.id DESC, a.kind
		LIMIT $6 OFFSET $7
	`
)

type ActivityRepository struct {
	databases Databases
}

func NewActivityRepository(databases Databases) *ActivityRepository {
	return &ActivityRepository{databases: databases}
}

func (this *ActivityRepository) List(
	ctx context.Context,
	deployments, checks, blockedOnly bool,
	environmentID null.Int,
	name string,
	limit, offset int,
) (events []model.ActivityEvent, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		filters := []any{deployments, checks, blockedOnly, environmentID, name}
		if err := tx.QueryRow(ctx, countActivityQuery, filters...).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting activity: %w", err))
		}

		rows, err := tx.Query(ctx, listActivityQuery, append(filters, limit, offset)...)
		if err != nil {
			panic(fmt.Errorf("error listing activity: %w", err))
		}

		events, err = pgx.AppendRows(make([]model.ActivityEvent, 0), rows, func(row pgx.CollectableRow) (model.ActivityEvent, error) {
			var event model.ActivityEvent
			err := row.Scan(
				&event.Kind,
				&event.ID,
				&event.At,
				&event.Participant.ID,
				&event.Participant.Name,
				&event.Participant.CurrentName,
				&event.Version,
				&event.PublicationID,
				&event.Environment.ID,
				&event.Environment.Name,
				&event.Environment.CurrentName,
				&event.Deployable,
				&event.RolledBack,
			)

			return event, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning activity: %w", err))
		}

		return true
	})

	return events, total
}
