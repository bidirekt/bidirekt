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
		FROM latest_contract_versions l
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

	graphDeclaredByOthersQuery = `
		SELECT EXISTS (
			SELECT 1
			FROM graphql_graph_members gm
			JOIN (
				SELECT participant_id, contract_id FROM current_deployments
				UNION ALL
				SELECT participant_id, contract_id FROM latest_contract_versions
			) used ON used.contract_id = gm.contract_id
			WHERE gm.graph_name = $1 AND used.participant_id <> $2
		)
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

// NewestConsumers are the participants whose newest published version consumes the provider, with that version.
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

// GraphDeclaredByOthers is whether a running or the newest version of another participant declares the graph.
func (this GraphLoader) GraphDeclaredByOthers(ctx context.Context, graph string, participantID int64) bool {
	var declared bool

	if err := repository.PoolOf(ctx, this.databases).QueryRow(ctx, graphDeclaredByOthersQuery, graph, participantID).Scan(&declared); err != nil {
		panic(fmt.Errorf("error checking who declares the graph: %w", err))
	}

	return declared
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
