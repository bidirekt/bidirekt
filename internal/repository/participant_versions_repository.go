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
	findParticipantVersionsHeaderQuery = `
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

	countParticipantPublishedVersionsQuery = `
		SELECT
			COUNT(*)
		FROM
			contract_versions
		WHERE
			participant_id = $1
	`

	listParticipantPublishedVersionsQuery = `
		SELECT
			cv.version,
			cv.created_at,
			COALESCE(array_agg(e.id ORDER BY e.position) FILTER (WHERE e.id IS NOT NULL), '{}'),
			COALESCE(array_agg(e.name ORDER BY e.position) FILTER (WHERE e.id IS NOT NULL), '{}')
		FROM
			contract_versions cv
		LEFT JOIN
			current_deployments cd ON cd.participant_id = cv.participant_id AND cd.version = cv.version
		LEFT JOIN
			environments e ON e.id = cd.environment_id
		WHERE
			cv.participant_id = $1
		GROUP BY
			cv.id
		ORDER BY
			cv.id DESC
		LIMIT $2 OFFSET $3
	`
)

type ParticipantVersionsRepository struct {
	pool  *pgxpool.Pool
	links []Links
}

func NewParticipantVersionsRepository(pool *pgxpool.Pool, links []Links) *ParticipantVersionsRepository {
	return &ParticipantVersionsRepository{pool: pool, links: links}
}

func (this *ParticipantVersionsRepository) FindHeader(ctx context.Context, name string) (*model.ParticipantHeader, bool) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	header := &model.ParticipantHeader{}
	err = tx.QueryRow(ctx, findParticipantVersionsHeaderQuery, name).Scan(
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
		panic(fmt.Errorf("error finding participant versions header: %w", err))
	}

	header.CalledBy = countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{header.Participant.ID}))[header.Participant.ID]

	return header, true
}

func (this *ParticipantVersionsRepository) ListPublishedVersions(
	ctx context.Context,
	participantID int64,
	limit, offset int,
) (versions []model.PublishedVersion, total int) {
	tx, err := this.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, countParticipantPublishedVersionsQuery, participantID).Scan(&total); err != nil {
		panic(fmt.Errorf("error counting participant published versions: %w", err))
	}

	rows, err := tx.Query(ctx, listParticipantPublishedVersionsQuery, participantID, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing participant published versions: %w", err))
	}

	versions, err = pgx.AppendRows(make([]model.PublishedVersion, 0), rows, func(row pgx.CollectableRow) (model.PublishedVersion, error) {
		var (
			version          model.PublishedVersion
			environmentIDs   []int64
			environmentNames []string
		)
		if err := row.Scan(&version.Version, &version.PublishedAt, &environmentIDs, &environmentNames); err != nil {
			return version, err
		}

		version.DeployedIn = make([]model.Environment, len(environmentIDs))
		for i := range environmentIDs {
			version.DeployedIn[i] = model.Environment{ID: environmentIDs[i], Name: environmentNames[i]}
		}

		return version, nil
	})
	if err != nil {
		panic(fmt.Errorf("error scanning participant published versions: %w", err))
	}

	return versions, total
}
