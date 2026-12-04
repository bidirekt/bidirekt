package graphql

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	insertQuery = `
		INSERT INTO graphql_resources
			(resource_id, protocol, operation, field, interaction)
		SELECT
			resource_id, 'graphql', operation, field, interaction
		FROM
			unnest($1::bigint[], $2::text[], $3::text[], $4::text[]) AS identity (resource_id, operation, field, interaction)
	`

	loadIdentitiesQuery = `
		SELECT
			resource_id,
			operation,
			field,
			interaction
		FROM
			graphql_resources
		WHERE
			resource_id = ANY($1)
	`
)

type Plugin struct{}

func New() Plugin {
	return Plugin{}
}

func (this Plugin) Protocol() model.Protocol {
	return graphqlmodel.Protocol
}

func (this Plugin) Insert(ctx context.Context, q repository.Querier, identities map[int64]model.ResourceIdentity) {
	resourceIDs := make([]int64, 0, len(identities))
	operations := make([]string, 0, len(identities))
	fields := make([]string, 0, len(identities))
	interactions := make([]string, 0, len(identities))

	for resourceID, identity := range identities {
		graphqlIdentity := identity.(graphqlmodel.Identity)
		resourceIDs = append(resourceIDs, resourceID)
		operations = append(operations, graphqlIdentity.Operation)
		fields = append(fields, graphqlIdentity.Field)
		interactions = append(interactions, graphqlIdentity.Interaction)
	}

	if _, err := q.Exec(ctx, insertQuery, resourceIDs, operations, fields, interactions); err != nil {
		panic(fmt.Errorf("error inserting graphql resource: %w", err))
	}
}

func (this Plugin) LoadIdentities(ctx context.Context, q repository.Querier, resourceIDs []int64) map[int64]model.ResourceIdentity {
	rows, err := q.Query(ctx, loadIdentitiesQuery, resourceIDs)
	if err != nil {
		panic(fmt.Errorf("error loading graphql resources: %w", err))
	}
	defer rows.Close()

	identities := make(map[int64]model.ResourceIdentity, len(resourceIDs))

	for rows.Next() {
		var resourceID int64
		var identity graphqlmodel.Identity

		if err := rows.Scan(&resourceID, &identity.Operation, &identity.Field, &identity.Interaction); err != nil {
			panic(fmt.Errorf("error scanning graphql resource: %w", err))
		}

		identities[resourceID] = identity
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading graphql resources: %w", err))
	}

	return identities
}
