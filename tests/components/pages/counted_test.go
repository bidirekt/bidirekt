package pages_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/stretchr/testify/assert"
)

func TestToCounted_IsPluralForEveryCountButOne(t *testing.T) {
	assert.Equal(t, "0 deployments", pages.ToCounted(0, "deployment"))
	assert.Equal(t, "1 deployment", pages.ToCounted(1, "deployment"))
	assert.Equal(t, "2 deployments", pages.ToCounted(2, "deployment"))
}
