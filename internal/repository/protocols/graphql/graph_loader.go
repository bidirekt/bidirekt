package graphql

import (
	"context"
	"fmt"

	graphqlmodel "github.com/bidirekt/bidirekt/internal/model/protocols/graphql"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	deployedMembersQuery = `
		SELECT cd.participant_id, cd.contract_id, cd.version
		FROM current_deployments cd
		JOIN graphql_graph_members gm ON gm.contract_id = cd.contract_id
		WHERE cd.environment_id = $1 AND gm.graph_name = $2
	`

	deployedConsumersQuery = `
		SELECT cd.participant_id, cd.contract_id, cd.version
		FROM current_deployments cd
		WHERE cd.environment_id = $1
		  AND EXISTS (
			SELECT 1 FROM declared_providers dp
			WHERE dp.contract_id = cd.contract_id AND dp.provider = $2
		  )
		ORDER BY cd.participant_id
	`

	deployedGraphQuery = `
		SELECT COALESCE((
			SELECT gm.graph_name
			FROM current_deployments cd
			JOIN graphql_graph_members gm ON gm.contract_id = cd.contract_id
			WHERE cd.environment_id = $1 AND cd.participant_id = $2
		), '')
	`

	newestConsumersQuery = `
		SELECT l.participant_id, l.contract_id, l.version
		FROM active_contract_versions l
		WHERE EXISTS (
			SELECT 1 FROM declared_providers dp
			WHERE dp.contract_id = l.contract_id AND dp.provider = $1
		)
		ORDER BY l.participant_id
	`

	newestGraphQuery = `
		SELECT COALESCE((
			SELECT gm.graph_name
			FROM latest_contract_versions l
			JOIN graphql_graph_members gm ON gm.contract_id = l.contract_id
			WHERE l.participant_id = $1
		), '')
	`

	newestMembersQuery = `
		SELECT DISTINCT ON (used.participant_id) used.participant_id, used.contract_id, used.version
		FROM (
			SELECT participant_id, contract_id, version, true AS newest, NULL::timestamptz AS deployed_at
			FROM latest_contract_versions
			WHERE participant_id = $2
			UNION ALL
			SELECT participant_id, contract_id, version, true, NULL
			FROM active_contract_versions
			WHERE participant_id <> $2
			UNION ALL
			SELECT participant_id, contract_id, version, false, deployed_at
			FROM current_deployments
			WHERE participant_id <> $2
		) used
		JOIN graphql_graph_members gm ON gm.contract_id = used.contract_id
		WHERE gm.graph_name = $1
		ORDER BY used.participant_id, used.newest DESC, used.deployed_at DESC
	`
)

type GraphLoader struct {
	databases repository.Databases
}

func NewGraphLoader(databases repository.Databases) GraphLoader {
	return GraphLoader{databases: databases}
}

func (this GraphLoader) GraphNamed(ctx context.Context, name string) bool {
	var named bool
	if err := repository.PoolOf(ctx, this.databases).QueryRow(ctx, graphNamedQuery, name).Scan(&named); err != nil {
		panic(fmt.Errorf("error checking graph name: %w", err))
	}

	return named
}

func (this GraphLoader) DeployedMembers(ctx context.Context, environmentID int64, graph string) []graphqlmodel.GraphContract {
	return this.graphContracts(ctx, deployedMembersQuery, environmentID, graph)
}

func (this GraphLoader) DeployedConsumers(ctx context.Context, environmentID int64, provider string) []graphqlmodel.GraphContract {
	return this.graphContracts(ctx, deployedConsumersQuery, environmentID, provider)
}

// NewestConsumers are the participants not decommissioned everywhere whose newest published version consumes the
// provider, with that version.
func (this GraphLoader) NewestConsumers(ctx context.Context, provider string) []graphqlmodel.GraphContract {
	return this.graphContracts(ctx, newestConsumersQuery, provider)
}

// DeployedGraph is the graph of the version the participant has deployed in the environment, empty when there is none.
func (this GraphLoader) DeployedGraph(ctx context.Context, environmentID, participantID int64) string {
	var graph string

	if err := repository.PoolOf(ctx, this.databases).QueryRow(ctx, deployedGraphQuery, environmentID, participantID).Scan(&graph); err != nil {
		panic(fmt.Errorf("error loading deployed graph: %w", err))
	}

	return graph
}

// NewestGraph is the graph the participant's newest published version declares, empty when there is none.
func (this GraphLoader) NewestGraph(ctx context.Context, participantID int64) string {
	var graph string

	if err := repository.PoolOf(ctx, this.databases).QueryRow(ctx, newestGraphQuery, participantID).Scan(&graph); err != nil {
		panic(fmt.Errorf("error loading newest graph: %w", err))
	}

	return graph
}

// NewestMembers are the versions a graph has outside any environment: the newest of the participant, and of each other
// one not decommissioned everywhere the newest or, when that left the graph, the last deployed of those that run in it.
func (this GraphLoader) NewestMembers(ctx context.Context, graph string, participantID int64) []graphqlmodel.GraphContract {
	return this.graphContracts(ctx, newestMembersQuery, graph, participantID)
}

func (this GraphLoader) graphContracts(ctx context.Context, query string, arguments ...any) []graphqlmodel.GraphContract {
	rows, err := repository.PoolOf(ctx, this.databases).Query(ctx, query, arguments...)
	if err != nil {
		panic(fmt.Errorf("error loading graph contracts of %v: %w", arguments, err))
	}
	defer rows.Close()

	var contracts []graphqlmodel.GraphContract

	for rows.Next() {
		var contract graphqlmodel.GraphContract
		if err := rows.Scan(&contract.ParticipantID, &contract.ContractID, &contract.Version); err != nil {
			panic(fmt.Errorf("error scanning graph contract of %v: %w", arguments, err))
		}

		contracts = append(contracts, contract)
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading graph contracts of %v: %w", arguments, err))
	}

	return contracts
}
