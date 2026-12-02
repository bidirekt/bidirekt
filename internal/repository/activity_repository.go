package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	activityEventsQuery = `
		SELECT
			'deployment' AS kind, d.id, d.deployed_at AS at, d.participant_id, d.version, d.environment_id,
			false AS deployable, d.rollback AS rolled_back
		FROM
			deployments d
		WHERE
			$1
			AND ($4::bigint IS NULL OR d.environment_id = $4)
		UNION ALL
		SELECT
			'check', c.id, c.created_at, c.participant_id, c.version, c.environment_id,
			c.deployable, false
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
			JOIN participants p ON p.id = a.participant_id
		WHERE
			strpos(p.name, $5) > 0
	`

	listActivityQuery = `
		SELECT
			a.kind, a.id, a.at, p.id, p.name, a.version, e.id, e.name, a.deployable, a.rolled_back
		FROM
			(` + activityEventsQuery + `) a
			JOIN participants p ON p.id = a.participant_id
			JOIN environments e ON e.id = a.environment_id
		WHERE
			strpos(p.name, $5) > 0
		ORDER BY
			a.at DESC, a.id DESC, a.kind
		LIMIT $6 OFFSET $7
	`

	listActivityEnvironmentsQuery = `
		SELECT id, name
		FROM environments
		ORDER BY position
	`
)

type ActivityRepository struct {
	pool *pgxpool.Pool
}

func NewActivityRepository(pool *pgxpool.Pool) *ActivityRepository {
	return &ActivityRepository{pool: pool}
}

func (this *ActivityRepository) ListEnvironments(ctx context.Context) []model.Environment {
	rows, err := this.pool.Query(ctx, listActivityEnvironmentsQuery)
	if err != nil {
		panic(fmt.Errorf("error listing activity environments: %w", err))
	}

	environments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Environment, error) {
		var environment model.Environment
		err := row.Scan(&environment.ID, &environment.Name)

		return environment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning activity environments: %w", err))
	}

	return environments
}

func (this *ActivityRepository) List(
	ctx context.Context,
	deployments, checks, blockedOnly bool,
	environmentID null.Int,
	name string,
	limit, offset int,
) (events []model.ActivityEvent, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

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
			&event.Version,
			&event.Environment.ID,
			&event.Environment.Name,
			&event.Deployable,
			&event.RolledBack,
		)

		return event, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning activity: %w", err))
	}

	return events, total
}
