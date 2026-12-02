package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	findParticipantOverviewHeaderQuery = `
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

	countParticipantCallsQuery = `
		SELECT
			COUNT(DISTINCT dp.provider)
		FROM
			latest_contract_versions l
			JOIN declared_providers dp ON dp.contract_id = l.contract_id
		WHERE
			l.participant_id = $1
	`

	listParticipantCallsQuery = `
		SELECT
			calls.provider, p.id IS NOT NULL
		FROM (
			SELECT DISTINCT
				dp.provider
			FROM
				latest_contract_versions l
				JOIN declared_providers dp ON dp.contract_id = l.contract_id
			WHERE
				l.participant_id = $1
		) calls
			LEFT JOIN participants p ON p.name = calls.provider
		ORDER BY
			calls.provider COLLATE "C"
		LIMIT $2 OFFSET $3
	`
)

type ParticipantOverviewRepository struct {
	pool  *pgxpool.Pool
	links []Links
}

func NewParticipantOverviewRepository(pool *pgxpool.Pool, links []Links) *ParticipantOverviewRepository {
	return &ParticipantOverviewRepository{pool: pool, links: links}
}

func (this *ParticipantOverviewRepository) FindHeader(ctx context.Context, name string) (*model.ParticipantHeader, bool) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	header := &model.ParticipantHeader{}
	err = tx.QueryRow(ctx, findParticipantOverviewHeaderQuery, name).Scan(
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
		panic(fmt.Errorf("error finding participant overview header: %w", err))
	}

	header.CalledBy = countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{header.Participant.ID}))[header.Participant.ID]

	return header, true
}

func (this *ParticipantOverviewRepository) ListCalls(
	ctx context.Context,
	participantID int64,
	limit, offset int,
) (providers []model.DeclaredProvider, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countParticipantCallsQuery, participantID).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting participant calls: %w", err))
	}

	rows, err := tx.Query(ctx, listParticipantCallsQuery, participantID, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing participant calls: %w", err))
	}

	providers, err = pgx.AppendRows(make([]model.DeclaredProvider, 0), rows, func(row pgx.CollectableRow) (model.DeclaredProvider, error) {
		var provider model.DeclaredProvider
		err := row.Scan(&provider.Name, &provider.Registered)

		return provider, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning participant calls: %w", err))
	}

	return providers, total
}

func (this *ParticipantOverviewRepository) ListCalledBy(
	ctx context.Context,
	participantID int64,
	limit, offset int,
) (consumers []string, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	calledBy := calledByOf(ctx, tx, this.links, []int64{participantID})

	return listCalledBy(ctx, tx, calledBy, limit, offset), countCalledBy(ctx, tx, calledBy)[participantID]
}
