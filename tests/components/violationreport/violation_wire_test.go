package violationreport_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func TestToViolationBodies_SendTheCodeItsDetailsAndTheSentence(t *testing.T) {
	bodies := violationreport.NewReporter(nil).ToViolationBodies([]violation.Violation{
		{
			ErrorCode: "members.empty",
			Path:      "schemas;Order;properties;status;members",
			Source:    "./api.yaml",
			Details:   map[string]any{"type": "enum"},
		},
		{ErrorCode: "schema.array_without_items", Path: "schemas;Pets", Source: "api.yaml"},
	})

	raw, err := json.Marshal(bodies)

	require.NoError(t, err)
	assert.JSONEq(t, `[{
		"code": "members.empty",
		"path": "schemas;Order;properties;status;members",
		"source": "./api.yaml",
		"details": {"type": "enum"},
		"text": [{"code": "\"members\""}, {"plain": " is empty at schemas Order properties status: list at least one value"}]
	}, {
		"code": "schema.array_without_items",
		"path": "schemas;Pets",
		"source": "api.yaml",
		"details": null,
		"text": [{"plain": "array schema without items at schemas Pets"}]
	}]`, string(raw))
}
