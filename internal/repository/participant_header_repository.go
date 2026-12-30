package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const findParticipantHeaderQuery = `
	SELECT
		p.id,
		p.name,
		p.decommissioned,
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

type ParticipantHeaderRepository struct {
	databases Databases
	links     []Links
}

func NewParticipantHeaderRepository(databases Databases, links []Links) *ParticipantHeaderRepository {
	return &ParticipantHeaderRepository{databases: databases, links: links}
}

func (this *ParticipantHeaderRepository) Find(ctx context.Context, name string) (header *model.ParticipantHeader, found bool) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		header = &model.ParticipantHeader{}
		err := tx.QueryRow(ctx, findParticipantHeaderQuery, name).Scan(
			&header.Participant.ID,
			&header.Participant.Name,
			&header.Participant.Decommissioned,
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
			panic(fmt.Errorf("error finding participant header: %w", err))
		}

		header.CalledBy = countCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{header.Participant.ID}))[header.Participant.ID]
		found = true

		return true
	})

	return header, found
}
