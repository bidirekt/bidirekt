package model_test

import (
	"testing"

	"github.com/bidirekt/broker/internal/model"
	"github.com/stretchr/testify/assert"
)

func TestBreakingCounterparts_AreTheCounterpartsThatAreNotDeployable(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "pets_api", Deployable: false},
		{CounterpartName: "orders_api", Deployable: true},
	}

	assert.Equal(t, []string{"pets_api"}, model.BreakingCounterparts(results))
}

func TestBreakingCounterparts_AreNoneWhenEveryCounterpartIsDeployable(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "pets_api", Deployable: true},
	}

	assert.Empty(t, model.BreakingCounterparts(results))
	assert.Empty(t, model.BreakingCounterparts(nil))
}

func TestBreakingCounterparts_AreSortedByName(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "stock_api", Deployable: false},
		{CounterpartName: "orders_api", Deployable: false},
		{CounterpartName: "pets_api", Deployable: false},
	}

	assert.Equal(t, []string{"orders_api", "pets_api", "stock_api"}, model.BreakingCounterparts(results))
}
