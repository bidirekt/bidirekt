package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	findParticipantChecksHeaderQuery = `
		SELECT
			p.id,
			p.name,
			lcv.version,
			(SELECT count(*) FROM contract_versions WHERE participant_id = p.id),
			(SELECT count(*) FROM deployments WHERE participant_id = p.id),
			(SELECT count(*) FROM compatibility_checks WHERE participant_id = p.id),
			(SELECT count(*) FROM (
				SELECT
					dp.provider
				FROM
					declared_providers dp
				WHERE
					dp.contract_id = lcv.contract_id
				UNION
				SELECT
					consumer.name
				FROM
					current_deployments cd
					JOIN participants consumer ON consumer.id = cd.participant_id
					JOIN declared_providers dp ON dp.contract_id = cd.contract_id
				WHERE
					dp.provider = p.name
			) relations)
		FROM
			participants p
			LEFT JOIN latest_contract_versions lcv ON lcv.participant_id = p.id
		WHERE
			p.name = $1
	`

	listParticipantChecksDeployedQuery = `
		SELECT
			e.id, e.name, cd.version
		FROM
			current_deployments cd
			JOIN environments e ON e.id = cd.environment_id
		WHERE
			cd.participant_id = $1
		ORDER BY
			e.position
	`

	countParticipantChecksQuery = `
		SELECT
			COUNT(*)
		FROM
			compatibility_checks
		WHERE
			participant_id = $1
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
		ORDER BY
			c.created_at DESC, c.id DESC
		LIMIT $2 OFFSET $3
	`
)

type ParticipantChecksHeader struct {
	Participant   model.Participant
	LatestVersion null.String
	Deployed      []model.Deployment
	Versions      int
	Deployments   int
	Checks        int
	Relations     int
}

type ParticipantChecksRepository struct {
	pool *pgxpool.Pool
}

func NewParticipantChecksRepository(pool *pgxpool.Pool) *ParticipantChecksRepository {
	return &ParticipantChecksRepository{pool: pool}
}

func (this *ParticipantChecksRepository) FindHeader(ctx context.Context, name string) (*ParticipantChecksHeader, bool) {
	header := &ParticipantChecksHeader{}

	err := this.pool.QueryRow(ctx, findParticipantChecksHeaderQuery, name).Scan(
		&header.Participant.ID,
		&header.Participant.Name,
		&header.LatestVersion,
		&header.Versions,
		&header.Deployments,
		&header.Checks,
		&header.Relations,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding participant checks header: %w", err))
	}

	rows, err := this.pool.Query(ctx, listParticipantChecksDeployedQuery, header.Participant.ID)
	if err != nil {
		panic(fmt.Errorf("error listing participant deployments now: %w", err))
	}

	header.Deployed, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Deployment, error) {
		deployment := model.Deployment{Environment: &model.Environment{}}
		err := row.Scan(&deployment.Environment.ID, &deployment.Environment.Name, &deployment.Version)
		return deployment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning participant deployments now: %w", err))
	}

	return header, true
}

func (this *ParticipantChecksRepository) ListChecks(
	ctx context.Context,
	participantID int64,
	limit, offset int,
) (checks []model.CompatibilityCheck, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countParticipantChecksQuery, participantID).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting participant checks: %w", err))
	}

	rows, err := tx.Query(ctx, listParticipantChecksQuery, participantID, limit, offset)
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

	return checks, total
}
