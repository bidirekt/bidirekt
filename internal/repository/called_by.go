package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// A participant is called by its own name in every environment, and by each of its aliases in the alias's environment.
const calledByCTE = `
	WITH names AS (
		SELECT id AS participant_id, NULL::bigint AS environment_id, name FROM participants WHERE id = ANY($1::bigint[])
		UNION ALL
		SELECT * FROM unnest($2::bigint[], $3::bigint[], $4::text[])
	), called_by AS (
		SELECT DISTINCT
			names.participant_id, consumer.name AS consumer
		FROM
			names
			JOIN declared_providers dp ON dp.provider = names.name
			JOIN current_deployments cd ON cd.contract_id = dp.contract_id
				AND (names.environment_id IS NULL OR cd.environment_id = names.environment_id)
			JOIN participants consumer ON consumer.id = cd.participant_id
	)
`

const (
	countCalledByQuery = calledByCTE + `
		SELECT participant_id, COUNT(*) FROM called_by GROUP BY participant_id
	`

	listCalledByQuery = calledByCTE + `
		SELECT consumer FROM called_by ORDER BY consumer COLLATE "C" LIMIT $5 OFFSET $6
	`
)

// calledByOf are the arguments of calledByCTE for the participants.
func calledByOf(ctx context.Context, q Querier, links []Links, participantIDs []int64) []any {
	var aliasParticipantIDs, aliasEnvironmentIDs []int64
	var aliasNames []string
	for _, protocol := range links {
		aliases := protocol.ProviderAliases(ctx, q, participantIDs)
		for _, participantID := range participantIDs {
			for _, alias := range aliases[participantID] {
				aliasParticipantIDs = append(aliasParticipantIDs, participantID)
				aliasEnvironmentIDs = append(aliasEnvironmentIDs, alias.EnvironmentID)
				aliasNames = append(aliasNames, alias.Name)
			}
		}
	}

	return []any{participantIDs, aliasParticipantIDs, aliasEnvironmentIDs, aliasNames}
}

func countCalledBy(ctx context.Context, q Querier, calledBy []any) map[int64]int {
	rows, err := q.Query(ctx, countCalledByQuery, calledBy...)
	if err != nil {
		panic(fmt.Errorf("error counting callers: %w", err))
	}

	counts := make(map[int64]int)
	var participantID int64
	var count int
	_, err = pgx.ForEachRow(rows, []any{&participantID, &count}, func() error {
		counts[participantID] = count
		return nil
	})
	if err != nil {
		panic(fmt.Errorf("error scanning callers: %w", err))
	}

	return counts
}

func listCalledBy(ctx context.Context, q Querier, calledBy []any, limit, offset int) []string {
	rows, err := q.Query(ctx, listCalledByQuery, append(calledBy, limit, offset)...)
	if err != nil {
		panic(fmt.Errorf("error listing callers: %w", err))
	}

	consumers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		panic(fmt.Errorf("error scanning callers: %w", err))
	}

	return consumers
}
