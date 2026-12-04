package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	countParticipantListingsQuery = `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE l.participant_id IS NULL)
		FROM
			participants p
			LEFT JOIN latest_contract_versions l ON l.participant_id = p.id
		WHERE
			strpos(p.name, $1) > 0
	`

	listParticipantListingsQuery = `
		SELECT
			p.id,
			p.name,
			l.version,
			l.created_at,
			(SELECT COUNT(DISTINCT dp.provider) FROM declared_providers dp WHERE dp.contract_id = l.contract_id)
		FROM
			participants p
			LEFT JOIN latest_contract_versions l ON l.participant_id = p.id
		WHERE
			strpos(p.name, $1) > 0
			AND (NOT $2 OR l.participant_id IS NULL)
		ORDER BY
			p.name COLLATE "C"
		LIMIT $3 OFFSET $4
	`
)

type ParticipantListingRepository struct {
	pool  *pgxpool.Pool
	links []Links
}

func NewParticipantListingRepository(pool *pgxpool.Pool, links []Links) *ParticipantListingRepository {
	return &ParticipantListingRepository{pool: pool, links: links}
}

func (this *ParticipantListingRepository) List(
	ctx context.Context,
	name string,
	neverPublished bool,
	limit, offset int,
) (participants []*model.ParticipantListing, all, neverPublishedTotal int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countParticipantListingsQuery, name).Scan(&all, &neverPublishedTotal); err != nil {
		panic(fmt.Errorf("error counting participants: %w", err))
	}

	rows, err := tx.Query(ctx, listParticipantListingsQuery, name, neverPublished, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing participants: %w", err))
	}

	participants, err = pgx.AppendRows(make([]*model.ParticipantListing, 0), rows, func(row pgx.CollectableRow) (*model.ParticipantListing, error) {
		participant := &model.ParticipantListing{}
		err := row.Scan(&participant.ID, &participant.Name, &participant.LatestVersion, &participant.PublishedAt, &participant.Calls)
		return participant, err
	})
	if err != nil {
		panic(fmt.Errorf("error listing participants: %w", err))
	}

	ids := make([]int64, 0, len(participants))
	for _, participant := range participants {
		ids = append(ids, participant.ID)
	}

	calledBy := countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, ids))
	for _, participant := range participants {
		participant.CalledBy = calledBy[participant.ID]
	}

	return participants, all, neverPublishedTotal
}
