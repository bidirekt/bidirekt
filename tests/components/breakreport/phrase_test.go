package breakreport_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
)

func TestPhrase_MarshalsToOneKeyPerSegment(t *testing.T) {
	raw, err := json.Marshal(breakreport.Phrase{breakreport.Name("checkout"), breakreport.Plain(" calls "), breakreport.Code("GET /pets")})

	require.NoError(t, err)
	assert.JSONEq(t, `[{"name": "checkout"}, {"plain": " calls "}, {"code": "GET /pets"}]`, string(raw))
}

func TestPhrase_WithoutSegmentsMarshalsToAnEmptyList(t *testing.T) {
	raw, err := json.Marshal(map[string]breakreport.Phrase{"text": nil})

	require.NoError(t, err)
	assert.JSONEq(t, `{"text": []}`, string(raw))
}
