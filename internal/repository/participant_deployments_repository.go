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
	findParticipantDeploymentsHeaderQuery = `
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

	listParticipantDeploymentEnvironmentsQuery = `
		SELECT id, name
		FROM environments
		ORDER BY position
	`

	countParticipantDeploymentsQuery = `
		SELECT COUNT(*)
		FROM deployments
		WHERE participant_id = $1 AND ($2::bigint IS NULL OR environment_id = $2)
	`

	listParticipantDeploymentsQuery = `
		SELECT d.id, d.version, e.id, e.name, d.rollback, d.deployed_at
		FROM deployments d
		JOIN environments e ON e.id = d.environment_id
		WHERE d.participant_id = $1 AND ($2::bigint IS NULL OR d.environment_id = $2)
		ORDER BY d.deployed_at DESC, d.id DESC
		LIMIT $3 OFFSET $4
	`
)

type ParticipantDeploymentsRepository struct {
	pool  *pgxpool.Pool
	links []Links
}

func NewParticipantDeploymentsRepository(pool *pgxpool.Pool, links []Links) *ParticipantDeploymentsRepository {
	return &ParticipantDeploymentsRepository{pool: pool, links: links}
}

func (this *ParticipantDeploymentsRepository) FindHeader(ctx context.Context, name string) (*model.ParticipantHeader, bool) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	header := &model.ParticipantHeader{}
	err = tx.QueryRow(ctx, findParticipantDeploymentsHeaderQuery, name).Scan(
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
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding participant deployments header: %w", err))
	}

	header.CalledBy = countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{header.Participant.ID}))[header.Participant.ID]

	return header, true
}

func (this *ParticipantDeploymentsRepository) ListEnvironments(ctx context.Context) []model.Environment {
	rows, err := this.pool.Query(ctx, listParticipantDeploymentEnvironmentsQuery)
	if err != nil {
		panic(fmt.Errorf("error listing environments: %w", err))
	}

	environments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Environment, error) {
		var environment model.Environment
		err := row.Scan(&environment.ID, &environment.Name)

		return environment, err
	})
	if err != nil {
		panic(fmt.Errorf("error listing environments: %w", err))
	}

	return environments
}

func (this *ParticipantDeploymentsRepository) List(
	ctx context.Context,
	participantID int64,
	environmentID null.Int,
	limit, offset int,
) (deployments []model.Deployment, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countParticipantDeploymentsQuery, participantID, environmentID).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting participant deployments: %w", err))
	}

	rows, err := tx.Query(ctx, listParticipantDeploymentsQuery, participantID, environmentID, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing participant deployments: %w", err))
	}

	deployments, err = pgx.AppendRows(make([]model.Deployment, 0), rows, func(row pgx.CollectableRow) (model.Deployment, error) {
		deployment := model.Deployment{Environment: &model.Environment{}}
		err := row.Scan(
			&deployment.ID,
			&deployment.Version,
			&deployment.Environment.ID,
			&deployment.Environment.Name,
			&deployment.Rollback,
			&deployment.DeployedAt,
		)

		return deployment, err
	})
	if err != nil {
		panic(fmt.Errorf("error listing participant deployments: %w", err))
	}

	return deployments, total
}
