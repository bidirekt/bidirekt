package breakreport_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
)

func TestToBreakingBody(t *testing.T) {
	for name, scenario := range map[string]struct {
		blocking model.BlockingCounterparts
		expected string
	}{
		"both halves": {
			model.BlockingCounterparts{Breaks: []string{"payments"}, NeedsDeployed: []string{"catalog"}},
			`{
				"breaks": ["payments"], "needsDeployed": ["catalog"],
				"text": [{"plain": "breaks "}, {"name": "payments"}, {"plain": " · needs "}, {"name": "catalog"}, {"plain": " deployed"}]
			}`,
		},
		"nothing blocks": {model.BlockingCounterparts{}, `{"breaks": [], "needsDeployed": [], "text": []}`},
	} {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(breakreport.ToBreakingBody(scenario.blocking))

			require.NoError(t, err)
			assert.JSONEq(t, scenario.expected, string(body))
		})
	}
}
