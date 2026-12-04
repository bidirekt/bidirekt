package validations_test

import (
	"strings"
	"testing"

	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/stretchr/testify/assert"
)

func TestParticipantName_AcceptsWordsJoinedByUnderscoreOrHyphen(t *testing.T) {
	for _, name := range []string{"orders", "v2", "orders_api", "orders-api", "orders_api_v2", "a1-b2_c3", strings.Repeat("a", 42)} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, validations.ParticipantName(name))
		})
	}
}

func TestParticipantName_RejectsAnythingButWordsJoinedByUnderscoreOrHyphen(t *testing.T) {
	for _, name := range []string{"", "Orders", "orders api", "_orders", "orders_", "-orders", "orders-", "orders__api", "orders--api", "orders_-api", "orders-_api", "orders.api"} {
		t.Run(name, func(t *testing.T) {
			assert.EqualError(t, validations.ParticipantName(name), "must be lowercase letters and digits, words joined by _ or -")
		})
	}
}

func TestParticipantName_RejectsMoreThan42Characters(t *testing.T) {
	assert.EqualError(t, validations.ParticipantName(strings.Repeat("a", 43)), "must be at most 42 characters")
}
