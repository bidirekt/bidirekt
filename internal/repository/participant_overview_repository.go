package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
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
	databases Databases
	links     []Links
}

func NewParticipantOverviewRepository(databases Databases, links []Links) *ParticipantOverviewRepository {
	return &ParticipantOverviewRepository{databases: databases, links: links}
}

func (this *ParticipantOverviewRepository) ListCalls(ctx context.Context, participantID int64, limit, offset int) []model.DeclaredProvider {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listParticipantCallsQuery, participantID, limit, offset)
	if err != nil {
		panic(fmt.Errorf("error listing participant calls: %w", err))
	}

	providers, err := pgx.AppendRows(make([]model.DeclaredProvider, 0), rows, func(row pgx.CollectableRow) (model.DeclaredProvider, error) {
		var provider model.DeclaredProvider
		err := row.Scan(&provider.Name, &provider.Registered)

		return provider, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning participant calls: %w", err))
	}

	return providers
}

func (this *ParticipantOverviewRepository) ListCalledBy(ctx context.Context, participantID int64, limit, offset int) (names []string) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		names = listCalledBy(ctx, tx, calledByOf(ctx, tx, this.links, []int64{participantID}), limit, offset)

		return true
	})

	return names
}
