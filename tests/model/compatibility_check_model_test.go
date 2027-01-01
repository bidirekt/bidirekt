package model_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

func TestToBlockingCounterparts_BreaksTheNotDeployableCounterpartsThatHaveAVersion(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "pets_api", CounterpartVersion: null.StringFrom("1.0.0"), Deployable: false},
		{CounterpartName: "orders_api", CounterpartVersion: null.StringFrom("2.0.0"), Deployable: true},
	}

	blocking := model.ToBlockingCounterparts(results)

	assert.Equal(t, []string{"pets_api"}, blocking.Breaks)
	assert.Empty(t, blocking.NeedsDeployed)
}

func TestToBlockingCounterparts_NeedsDeployedTheNotDeployableCounterpartsWithoutAVersion(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "pets_api", Deployable: false},
		{CounterpartName: "orders_api", Deployable: true},
	}

	blocking := model.ToBlockingCounterparts(results)

	assert.Empty(t, blocking.Breaks)
	assert.Equal(t, []string{"pets_api"}, blocking.NeedsDeployed)
}

func TestToBlockingCounterparts_AreNoneWhenEveryCounterpartIsDeployable(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "pets_api", CounterpartVersion: null.StringFrom("1.0.0"), Deployable: true},
		{CounterpartName: "orders_api", Deployable: true},
	}

	assert.Equal(t, model.BlockingCounterparts{}, model.ToBlockingCounterparts(results))
	assert.Equal(t, model.BlockingCounterparts{}, model.ToBlockingCounterparts(nil))
}

func TestToBlockingCounterparts_SortsEachKindByName(t *testing.T) {
	results := []model.CompatibilityCheckResult{
		{CounterpartName: "stock_api", CounterpartVersion: null.StringFrom("1.0.0"), Deployable: false},
		{CounterpartName: "orders_api", CounterpartVersion: null.StringFrom("1.0.0"), Deployable: false},
		{CounterpartName: "users_api", Deployable: false},
		{CounterpartName: "pets_api", Deployable: false},
	}

	blocking := model.ToBlockingCounterparts(results)

	assert.Equal(t, []string{"orders_api", "stock_api"}, blocking.Breaks)
	assert.Equal(t, []string{"pets_api", "users_api"}, blocking.NeedsDeployed)
}
