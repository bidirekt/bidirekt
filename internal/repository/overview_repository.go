package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	countOverviewNumbersQuery = `
		SELECT
			(SELECT COUNT(*) FROM participants),
			(SELECT COUNT(*) FROM participants p LEFT JOIN latest_contract_versions l ON l.participant_id = p.id WHERE l.participant_id IS NULL),
			(SELECT COUNT(*) FROM environments),
			(SELECT COUNT(*) FROM contract_versions WHERE participant_id IS NOT NULL),
			(SELECT COUNT(*) FROM compatibility_checks WHERE created_at >= date_trunc('month', now(), 'UTC')),
			EXISTS (SELECT 1 FROM contract_versions)
				OR EXISTS (SELECT 1 FROM deployments)
				OR EXISTS (SELECT 1 FROM compatibility_checks)
				OR EXISTS (SELECT 1 FROM registry_changes),
			EXISTS (SELECT 1 FROM compatibility_checks),
			EXISTS (SELECT 1 FROM deployments)
	`

	listOverviewEnvironmentsQuery = `
		SELECT
			e.id, e.name, (SELECT COUNT(*) FROM current_deployments c WHERE c.environment_id = e.id)
		FROM
			environments e
		ORDER BY
			e.position
	`

	listOverviewDaysQuery = `
		WITH checks AS (
			SELECT
				date_trunc('day', created_at AT TIME ZONE 'UTC') AS day,
				COUNT(*) FILTER (WHERE deployable) AS deployable,
				COUNT(*) FILTER (WHERE NOT deployable) AS blocked
			FROM
				compatibility_checks
			WHERE
				created_at >= $1
			GROUP BY
				1
		), deployed AS (
			SELECT
				date_trunc('day', deployed_at AT TIME ZONE 'UTC') AS day,
				COUNT(*) AS deployments
			FROM
				deployments
			WHERE
				deployed_at >= $1
			GROUP BY
				1
		)
		SELECT
			COALESCE(c.day, d.day), COALESCE(c.deployable, 0), COALESCE(c.blocked, 0), COALESCE(d.deployments, 0)
		FROM
			checks c
			FULL JOIN deployed d ON d.day = c.day
	`
)

type OverviewRepository struct {
	databases Databases
}

func NewOverviewRepository(databases Databases) *OverviewRepository {
	return &OverviewRepository{databases: databases}
}

func (this *OverviewRepository) Read(ctx context.Context, since time.Time) (overview model.Overview) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		err := tx.QueryRow(ctx, countOverviewNumbersQuery).Scan(
			&overview.Numbers.Participants,
			&overview.Numbers.NeverPublished,
			&overview.Numbers.Environments,
			&overview.Numbers.VersionsPublished,
			&overview.Numbers.ChecksThisMonth,
			&overview.HasHistory,
			&overview.Recorded.Checks,
			&overview.Recorded.Deployments,
		)
		if err != nil {
			panic(fmt.Errorf("error counting overview numbers: %w", err))
		}

		rows, err := tx.Query(ctx, listOverviewEnvironmentsQuery)
		if err != nil {
			panic(fmt.Errorf("error listing overview environments: %w", err))
		}

		overview.Environments, err = pgx.AppendRows(make([]model.OverviewEnvironment, 0), rows, func(row pgx.CollectableRow) (model.OverviewEnvironment, error) {
			var environment model.OverviewEnvironment
			err := row.Scan(&environment.Environment.ID, &environment.Environment.Name, &environment.Running)

			return environment, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning overview environments: %w", err))
		}

		rows, err = tx.Query(ctx, listOverviewDaysQuery, since)
		if err != nil {
			panic(fmt.Errorf("error listing overview days: %w", err))
		}

		overview.Days, err = pgx.AppendRows(make([]model.OverviewDay, 0), rows, func(row pgx.CollectableRow) (model.OverviewDay, error) {
			var day model.OverviewDay
			err := row.Scan(&day.Day, &day.Deployable, &day.Blocked, &day.Deployments)

			return day, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning overview days: %w", err))
		}

		return true
	})

	return overview
}
