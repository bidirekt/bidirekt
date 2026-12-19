package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	findParticipantChecksHeaderQuery = `
		SELECT
			p.id,
			p.name,
			l.version,
			l.created_at,
			(SELECT COUNT(DISTINCT dp.provider) FROM declared_providers dp WHERE dp.contract_id = l.contract_id),
			(SELECT COUNT(*) FROM environments),
			(SELECT COUNT(*) FROM contract_versions WHERE participant_id = p.id),
			(SELECT COUNT(*) FROM deployments WHERE participant_id = p.id),
			(SELECT COUNT(*) FROM compatibility_checks WHERE participant_id = p.id)
		FROM
			participants p
			LEFT JOIN latest_contract_versions l ON l.participant_id = p.id
		WHERE
			p.name = $1
	`

	countParticipantChecksQuery = `
		SELECT
			COUNT(*)
		FROM
			compatibility_checks
		WHERE
			participant_id = $1
			AND (NOT $2 OR NOT deployable)
	`

	listParticipantChecksQuery = `
		SELECT
			c.id, c.participant_id, p.name, c.contract_id, c.version, c.environment_id,
			COALESCE(c.environment_name, e.name), c.deployable, c.report, c.created_at
		FROM
			compatibility_checks c
			JOIN participants p ON p.id = c.participant_id
			JOIN environments e ON e.id = c.environment_id
		WHERE
			c.participant_id = $1
			AND (NOT $2 OR NOT c.deployable)
		ORDER BY
			c.created_at DESC, c.id DESC
		LIMIT $3 OFFSET $4
	`
)

type ParticipantChecksRepository struct {
	pool  *pgxpool.Pool
	links []Links
}

func NewParticipantChecksRepository(pool *pgxpool.Pool, links []Links) *ParticipantChecksRepository {
	return &ParticipantChecksRepository{pool: pool, links: links}
}

func (this *ParticipantChecksRepository) FindHeader(ctx context.Context, name string) (header *model.ParticipantHeader, found bool) {
	inTransaction(ctx, this.pool, readOnlySnapshot, func(tx pgx.Tx) bool {
		header = &model.ParticipantHeader{}
		err := tx.QueryRow(ctx, findParticipantChecksHeaderQuery, name).Scan(
			&header.Participant.ID,
			&header.Participant.Name,
			&header.LatestVersion,
			&header.PublishedAt,
			&header.Calls,
			&header.Environments,
			&header.Versions,
			&header.Deployments,
			&header.Checks,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			header = nil
			return true
		}
		if err != nil {
			panic(fmt.Errorf("error finding participant checks header: %w", err))
		}

		header.CalledBy = countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{header.Participant.ID}))[header.Participant.ID]
		found = true

		return true
	})

	return header, found
}

func (this *ParticipantChecksRepository) ListChecks(
	ctx context.Context,
	participantID int64,
	blocked bool,
	limit, offset int,
) (checks []model.CompatibilityCheck, total int) {
	inTransaction(ctx, this.pool, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countParticipantChecksQuery, participantID, blocked).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting participant checks: %w", err))
		}

		rows, err := tx.Query(ctx, listParticipantChecksQuery, participantID, blocked, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing participant checks: %w", err))
		}

		checks, err = pgx.AppendRows(make([]model.CompatibilityCheck, 0), rows, func(row pgx.CollectableRow) (model.CompatibilityCheck, error) {
			var check model.CompatibilityCheck
			err := row.Scan(
				&check.ID,
				&check.ParticipantID,
				&check.ParticipantName,
				&check.ContractID,
				&check.Version,
				&check.EnvironmentID,
				&check.EnvironmentName,
				&check.Deployable,
				&check.Report,
				&check.CreatedAt,
			)
			return check, err
		})
		if err != nil {
			panic(fmt.Errorf("error scanning participant checks: %w", err))
		}

		return true
	})

	return checks, total
}
