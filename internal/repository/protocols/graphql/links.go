package graphql

import (
	"context"
	"fmt"
	"net/url"

	"github.com/bidirekt/broker/internal/repository"
)

const graphsNamedQuery = `
	SELECT DISTINCT graph_name FROM graphql_graph_members WHERE graph_name = ANY($1)
`

const deployedGraphsQuery = `
	SELECT
		cd.participant_id, e.id, gm.graph_name
	FROM
		current_deployments cd
	JOIN
		environments e ON e.id = cd.environment_id
	JOIN
		graphql_graph_members gm ON gm.contract_id = cd.contract_id
	WHERE
		cd.participant_id = ANY($1)
	ORDER BY
		e.position
`

// ParticipantLinks are the graph of each environment's deployed version of the participant.
func (this Plugin) ParticipantLinks(ctx context.Context, q repository.Querier, participantID int64) []repository.Link {
	var links []repository.Link
	for _, graph := range deployedGraphs(ctx, q, []int64{participantID})[participantID] {
		links = append(links, repository.Link{EnvironmentID: graph.EnvironmentID, Label: "graph " + graph.Name, URL: graphURL(graph.Name)})
	}

	return links
}

// ProviderAliases are the graph of each environment's deployed version of each participant: its graph's consumers there call it.
func (this Plugin) ProviderAliases(ctx context.Context, q repository.Querier, participantIDs []int64) map[int64][]repository.EnvironmentName {
	return deployedGraphs(ctx, q, participantIDs)
}

func (this Plugin) CounterpartURL(ctx context.Context, q repository.Querier, name string) (string, bool) {
	if !NewGraphLoader(q).GraphNamed(ctx, name) {
		return "", false
	}

	return graphURL(name), true
}

func (this Plugin) CounterpartURLs(ctx context.Context, q repository.Querier, names []string) map[string]string {
	rows, err := q.Query(ctx, graphsNamedQuery, names)
	if err != nil {
		panic(fmt.Errorf("error listing graph names: %w", err))
	}

	defer rows.Close()

	urls := map[string]string{}

	for rows.Next() {
		var graph string
		if err := rows.Scan(&graph); err != nil {
			panic(fmt.Errorf("error scanning graph name: %w", err))
		}

		urls[graph] = graphURL(graph)
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading graph names: %w", err))
	}

	return urls
}

func deployedGraphs(ctx context.Context, q repository.Querier, participantIDs []int64) map[int64][]repository.EnvironmentName {
	rows, err := q.Query(ctx, deployedGraphsQuery, participantIDs)
	if err != nil {
		panic(fmt.Errorf("error listing deployed graphs: %w", err))
	}

	defer rows.Close()

	graphs := make(map[int64][]repository.EnvironmentName)

	for rows.Next() {
		var participantID int64
		var graph repository.EnvironmentName
		if err := rows.Scan(&participantID, &graph.EnvironmentID, &graph.Name); err != nil {
			panic(fmt.Errorf("error scanning deployed graph: %w", err))
		}

		graphs[participantID] = append(graphs[participantID], graph)
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading deployed graphs: %w", err))
	}

	return graphs
}

func graphURL(graph string) string {
	return "/graphs/" + url.PathEscape(graph)
}
