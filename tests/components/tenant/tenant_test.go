package tenant_test

import (
	"context"
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/stretchr/testify/assert"
)

func TestIsID_AcceptsALowerCaseHyphenatedUUID(t *testing.T) {
	assert.True(t, tenant.IsID("0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"))
}

func TestIsID_RefusesAnythingElse(t *testing.T) {
	for _, value := range []string{
		"",
		"acme",
		"0B6F1E9C-6D2A-4C8E-9F3B-7A1D2E3F4A5B",
		"0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b",
		"{0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b}",
		"0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5",
		"0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5bc",
		"0b6f1e9c_6d2a_4c8e_9f3b_7a1d2e3f4a5b",
		"0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5g",
	} {
		t.Run(value, func(t *testing.T) {
			assert.False(t, tenant.IsID(value))
		})
	}
}

func TestFrom_ReturnsTheTenantPutWithWith(t *testing.T) {
	ctx := tenant.With(context.Background(), "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b")

	assert.Equal(t, "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b", tenant.From(ctx))
}

func TestFrom_IsEmptyWithoutATenant(t *testing.T) {
	assert.Empty(t, tenant.From(context.Background()))
}

func TestPoolFrom_FindsNoPoolUnlessOneWasBound(t *testing.T) {
	_, found := tenant.PoolFrom(context.Background())

	assert.False(t, found)
}
