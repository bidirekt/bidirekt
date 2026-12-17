package graphql_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	apolloSets  = "testdata/apollo"
	apolloGraph = "apollo_graph"
)

// A subgraph is published with the YAML that puts it in its graph, as publish requires.
var apolloGraphFile = model.ContractFile{Source: "graph.yaml", Content: "contract: bidirekt\nprovides:\n  graphql:\n    graph: " + apolloGraph + "\n"}

type apolloResult struct {
	Composes bool `json:"composes"`
}

var parityInterpreter = contractfiles.NewInterpreter(
	protocol.NewRegistry([]protocol.Protocol{restcontracts.New(), graphqlcontracts.New()}),
	[]contractfiles.FileFormat{graphqlcontracts.NewSDLFormat()},
)

func apolloSetNames(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(apolloSets)
	require.NoError(t, err)

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}

	return names
}

func readApolloResult(t *testing.T, set string) apolloResult {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(apolloSets, set, "apollo.json"))
	require.NoError(t, err)

	var result apolloResult
	require.NoError(t, json.Unmarshal(content, &result))

	return result
}

// Each subgraph is published on its own, its participant named after its file, then the graph is composed. The
// reasons are why publish or composition refuses the set; none means the broker composes it.
func refusalsOfApolloSet(t *testing.T, set string) []string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(apolloSets, set, "*.graphql"))
	require.NoError(t, err)
	require.NotEmpty(t, paths)

	var reasons []string
	members := make([]*model.PersistedContract, 0, len(paths))

	for _, path := range paths {
		content, err := os.ReadFile(path)
		require.NoError(t, err)

		source := filepath.Base(path)
		participant := &model.Participant{ID: 1, Name: strings.TrimSuffix(source, filepath.Ext(source))}

		uploaded, violations, readErr, err := parityInterpreter.ToUploadedContract([]model.ContractFile{apolloGraphFile, {Source: source, Content: string(content)}}, participant, "1.0.0")
		require.NoError(t, err)

		if readErr != nil {
			reasons = append(reasons, readErr.Error())

			continue
		}

		for _, refused := range violations {
			reasons = append(reasons, source+": "+refused.ErrorCode)
		}

		if len(violations) > 0 {
			continue
		}

		members = append(members, &model.PersistedContract{
			ParticipantName: uploaded.ParticipantName,
			Version:         uploaded.Version,
			Schemas:         uploaded.Schemas,
			Extensions:      uploaded.Extensions,
		})
	}

	if len(reasons) > 0 {
		return reasons
	}

	_, _, errors := graphqlcontracts.ToComposedGraph(apolloGraph, members)

	return errors
}

func TestApolloParity_EverySetApolloComposes_TheBrokerComposes(t *testing.T) {
	for _, set := range apolloSetNames(t) {
		t.Run(set, func(t *testing.T) {
			if !readApolloResult(t, set).Composes {
				t.Skip("Apollo doesn't compose it")
			}

			assert.Empty(t, refusalsOfApolloSet(t, set), "Apollo composes this set, but the broker refuses it")
		})
	}
}
