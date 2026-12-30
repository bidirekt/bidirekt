package validations_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/stretchr/testify/assert"
)

func TestUnreservedParticipantName_RejectsTheSegmentOfTheCreateParticipantPage(t *testing.T) {
	assert.EqualError(t, validations.UnreservedParticipantName("new-participant"),
		`"new-participant" is reserved for the create participant page; pick another participant name`)
}

func TestUnreservedParticipantName_AcceptsAnyOtherName(t *testing.T) {
	for _, name := range []string{"orders_api", "new-participants", "new_participant"} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, validations.UnreservedParticipantName(name))
		})
	}
}
