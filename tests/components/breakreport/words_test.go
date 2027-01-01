package breakreport_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
)

func TestToCellLabel(t *testing.T) {
	for state, label := range map[model.CellState]string{
		model.CellUpToDate:       "Deployed",
		model.CellBlocked:        "Blocked",
		model.CellReady:          "Can deploy",
		model.CellNotAsked:       "Not checked yet",
		model.CellDecommissioned: "Decommissioned",
	} {
		assert.Equal(t, label, breakreport.ToCellLabel(state))
	}
}

func TestToVersionLabel(t *testing.T) {
	for state, label := range map[model.VersionPageState]string{
		model.VersionDeployedNow:    "Deployed",
		model.VersionBlocked:        "Blocked",
		model.VersionReady:          "Can deploy",
		model.VersionNotDeployed:    "Not deployed",
		model.VersionNotAsked:       "Not checked yet",
		model.VersionDecommissioned: "Decommissioned",
	} {
		assert.Equal(t, label, breakreport.ToVersionLabel(state))
	}
}

func TestToCounterpartLabel(t *testing.T) {
	assert.Equal(t, "Can deploy", breakreport.ToCounterpartLabel(true, 0))
	assert.Equal(t, "Blocked", breakreport.ToCounterpartLabel(false, 0))
	assert.Equal(t, "1 break", breakreport.ToCounterpartLabel(false, 1))
	assert.Equal(t, "3 breaks", breakreport.ToCounterpartLabel(false, 3))
}

func TestToBlockedSummary(t *testing.T) {
	breaks, needsDeployed := []string{"orders", "payments"}, []string{"catalog"}

	assert.Equal(t, breakreport.Phrase{
		breakreport.Plain("breaks "), breakreport.Name("orders"), breakreport.Plain(", "), breakreport.Name("payments"),
		breakreport.Plain(" · needs "), breakreport.Name("catalog"), breakreport.Plain(" deployed"),
	}, breakreport.ToBlockedSummary(model.BlockingCounterparts{Breaks: breaks, NeedsDeployed: needsDeployed}))
	assert.Equal(t, "breaks orders, payments", breakreport.ToBlockedSummary(model.BlockingCounterparts{Breaks: breaks}).String())
	assert.Equal(t, "needs catalog deployed", breakreport.ToBlockedSummary(model.BlockingCounterparts{NeedsDeployed: needsDeployed}).String())
	assert.Empty(t, breakreport.ToBlockedSummary(model.BlockingCounterparts{}))
}
