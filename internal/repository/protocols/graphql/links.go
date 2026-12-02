package graphql

import (
	"context"
	"fmt"
	"net/url"

	"github.com/bidirekt/broker/internal/repository"
)

const deployedGraphsQuery = `
	SELECT
		e.id, gm.graph_name
	FROM
		current_deployments cd
	JOIN
		environments e ON e.id = cd.environment_id
	JOIN
		graphql_graph_members gm ON gm.contract_id = cd.contract_id
	WHERE
		cd.participant_id = $1
	ORDER BY
		e.position
`

// ParticipantLinks are the graph of each environment's deployed version of the participant.
func (this Plugin) ParticipantLinks(ctx context.Context, q repository.Querier, participantID int64) []repository.Link {
	var links []repository.Link
	for _, graph := range deployedGraphs(ctx, q, participantID) {
		links = append(links, repository.Link{EnvironmentID: graph.EnvironmentID, Label: "graph " + graph.Name, URL: graphURL(graph.Name)})
	}

	return links
}

// ProviderAliases are the graph of each environment's deployed version of the participant: its graph's consumers there call it.
func (this Plugin) ProviderAliases(ctx context.Context, q repository.Querier, participantID int64) []repository.EnvironmentName {
	return deployedGraphs(ctx, q, participantID)
}

func (this Plugin) CounterpartURL(ctx context.Context, q repository.Querier, name string) (string, bool) {
	if !NewGraphLoader(q).GraphNamed(ctx, name) {
		return "", false
	}

	return graphURL(name), true
}

func deployedGraphs(ctx context.Context, q repository.Querier, participantID int64) []repository.EnvironmentName {
	rows, err := q.Query(ctx, deployedGraphsQuery, participantID)
	if err != nil {
		panic(fmt.Errorf("error listing deployed graphs: %w", err))
	}

	defer rows.Close()

	var graphs []repository.EnvironmentName

	for rows.Next() {
		var graph repository.EnvironmentName
		if err := rows.Scan(&graph.EnvironmentID, &graph.Name); err != nil {
			panic(fmt.Errorf("error scanning deployed graph: %w", err))
		}

		graphs = append(graphs, graph)
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading deployed graphs: %w", err))
	}

	return graphs
}

func graphURL(graph string) string {
	return "/graphs/" + url.PathEscape(graph)
}
