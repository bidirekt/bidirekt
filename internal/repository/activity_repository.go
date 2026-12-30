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
			'publication' AS kind, cv.id, cv.created_at AS at, cv.participant_id, cv.participant_name, cv.version,
			cv.id AS contract_version_id, NULL::bigint AS environment_id, NULL::text AS environment_name, NULL::text AS new_name,
			false AS deployable, false AS rolled_back
		FROM
			contract_versions cv
		WHERE
			$1
			AND $6::bigint IS NULL
		UNION ALL
		SELECT
			'deployment', d.id, d.deployed_at, d.participant_id, d.participant_name, d.version,
			d.contract_version_id, d.environment_id, d.environment_name, NULL,
			false, d.rollback
		FROM
			deployments d
		WHERE
			$2
			AND ($6 IS NULL OR d.environment_id = $6)
		UNION ALL
		SELECT
			'check', c.id, c.created_at, c.participant_id, c.participant_name, c.version,
			c.contract_version_id, c.environment_id, c.environment_name, NULL,
			c.deployable, false
		FROM
			compatibility_checks c
		WHERE
			$3
			AND (NOT $4 OR NOT c.deployable)
			AND ($6 IS NULL OR c.environment_id = $6)
		UNION ALL
		SELECT
			r.kind, r.id, r.created_at, r.participant_id, r.participant_name, '',
			NULL, r.environment_id, r.environment_name, r.new_name,
			false, false
		FROM
			registry_changes r
		WHERE
			$5
			AND ($6 IS NULL OR r.environment_id = $6)
	`

	// A change to an environment has no participant name, so any name typed leaves it out.
	activityOfParticipantCondition = `
		(
			$7::text = ''
			OR strpos(a.participant_name, $7) > 0
			OR (a.participant_name IS NOT NULL AND strpos(a.new_name, $7) > 0)
		)
	`

	countActivityQuery = `
		SELECT
			COUNT(*)
		FROM
			(` + activityEventsQuery + `) a
		WHERE
			` + activityOfParticipantCondition + `
	`

	listActivityQuery = `
		SELECT
			a.kind, a.id, a.at, a.participant_id, COALESCE(a.participant_name, ''), p.name, a.version, a.contract_version_id,
			a.environment_id, a.environment_name, e.name, a.new_name, a.deployable, a.rolled_back
		FROM
			(` + activityEventsQuery + `) a
			LEFT JOIN participants p ON p.id = a.participant_id
			LEFT JOIN environments e ON e.id = a.environment_id
		WHERE
			` + activityOfParticipantCondition + `
		ORDER BY
			a.at DESC, a.id DESC, a.kind
		LIMIT $8 OFFSET $9
	`
)

type ActivityFilter struct {
	Publications bool
	Deployments  bool
	Checks       bool
	// BlockedOnly narrows the checks.
	BlockedOnly     bool
	Changes         bool
	EnvironmentID   null.Int
	ParticipantName string
}

type ActivityRepository struct {
	databases Databases
}

func NewActivityRepository(databases Databases) *ActivityRepository {
	return &ActivityRepository{databases: databases}
}

func (this *ActivityRepository) List(
	ctx context.Context,
	filter ActivityFilter,
	limit, offset int,
) (events []model.ActivityEvent, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		filters := []any{
			filter.Publications,
			filter.Deployments,
			filter.Checks,
			filter.BlockedOnly,
			filter.Changes,
			filter.EnvironmentID,
			filter.ParticipantName,
		}
		if err := tx.QueryRow(ctx, countActivityQuery, filters...).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting activity: %w", err))
		}

		rows, err := tx.Query(ctx, listActivityQuery, append(filters, limit, offset)...)
		if err != nil {
			panic(fmt.Errorf("error listing activity: %w", err))
		}

		events, err = pgx.AppendRows(make([]model.ActivityEvent, 0), rows, func(row pgx.CollectableRow) (model.ActivityEvent, error) {
			var event model.ActivityEvent
			var environment model.HistoryEnvironment
			var environmentName null.String
			err := row.Scan(
				&event.Kind,
				&event.ID,
				&event.At,
				&event.Participant.ID,
				&event.Participant.Name,
				&event.Participant.CurrentName,
				&event.Version,
				&event.PublicationID,
				&environment.ID,
				&environmentName,
				&environment.CurrentName,
				&event.NewName,
				&event.Deployable,
				&event.RolledBack,
			)
			if environmentName.Valid {
				environment.Name = environmentName.String
				event.Environment = &environment
			}

			return event, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning activity: %w", err))
		}

		return true
	})

	return events, total
}
