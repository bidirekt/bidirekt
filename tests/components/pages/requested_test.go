package pages_test

import (
	"net/http/httptest"
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/gofiber/fiber/v3"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type requestedTab string

var requestedTabs = []requestedTab{"all", "blocked"}

type requestedOutcome struct {
	environmentID null.Int
	environmentOK bool
	tab           requestedTab
	tabOK         bool
}

func requestedFor(t *testing.T, target string) requestedOutcome {
	t.Helper()

	var outcome requestedOutcome
	app := fiber.New()
	app.Get("/*", func(ctx fiber.Ctx) error {
		outcome.environmentID, outcome.environmentOK = pages.RequestedEnvironmentID(ctx, "environment")
		outcome.tab, outcome.tabOK = pages.RequestedTab(ctx, "tab", requestedTabs)

		return ctx.SendStatus(fiber.StatusNoContent)
	})

	_, err := app.Test(httptest.NewRequest(fiber.MethodGet, target, nil))
	require.NoError(t, err)

	return outcome
}

func TestRequestedEnvironmentIDIsEveryEnvironmentWhenAbsentOrEmpty(t *testing.T) {
	for _, target := range []string{"/things", "/things?environment="} {
		outcome := requestedFor(t, target)

		assert.True(t, outcome.environmentOK, target)
		assert.False(t, outcome.environmentID.Valid, target)
	}
}

func TestRequestedEnvironmentIDIsTheGivenID(t *testing.T) {
	outcome := requestedFor(t, "/things?environment=7")

	assert.True(t, outcome.environmentOK)
	assert.Equal(t, null.IntFrom(7), outcome.environmentID)
}

func TestRequestedEnvironmentIDRejectsANonCanonicalValue(t *testing.T) {
	for _, raw := range []string{"0", "01", "%2B1", "-1", "abc"} {
		outcome := requestedFor(t, "/things?environment="+raw)

		assert.False(t, outcome.environmentOK, "raw %q", raw)
	}
}

func TestRequestedTabIsTheFirstWhenAbsent(t *testing.T) {
	outcome := requestedFor(t, "/things")

	assert.True(t, outcome.tabOK)
	assert.Equal(t, requestedTab("all"), outcome.tab)
}

func TestRequestedTabIsTheGivenKnownTab(t *testing.T) {
	outcome := requestedFor(t, "/things?tab=blocked")

	assert.True(t, outcome.tabOK)
	assert.Equal(t, requestedTab("blocked"), outcome.tab)
}

func TestRequestedTabRejectsAnUnknownOrEmptyTab(t *testing.T) {
	for _, raw := range []string{"", "ready", "ALL"} {
		outcome := requestedFor(t, "/things?tab="+raw)

		assert.False(t, outcome.tabOK, "raw %q", raw)
	}
}
