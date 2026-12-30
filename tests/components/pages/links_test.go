package pages_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/stretchr/testify/assert"
)

func TestParticipantURLLeadsToTheParticipantPage(t *testing.T) {
	assert.Equal(t, "/participants/orders_api", pages.ParticipantURL("orders_api"))
	assert.Equal(t, "/participants/orders%2Fapi", pages.ParticipantURL("orders/api"))
}

func TestVersionURLLeadsToTheVersionPage(t *testing.T) {
	assert.Equal(t, "/participants/orders_api/versions/1.4.0", pages.VersionURL("orders_api", "1.4.0"))
	assert.Equal(t, "/participants/orders_api/versions/release%2F1.0", pages.VersionURL("orders_api", "release/1.0"))
}

func TestVersionURLIsEmptyForAVersionNoPathCanReach(t *testing.T) {
	for _, version := range []string{"", ".", ".."} {
		assert.Empty(t, pages.VersionURL("orders_api", version), "version %q", version)
	}
}
