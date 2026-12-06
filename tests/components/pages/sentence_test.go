package pages_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/stretchr/testify/assert"
)

func TestSentenceCapitalizesOnlyTheFirstLetter(t *testing.T) {
	assert.Equal(t, "Participant already exists", pages.Sentence("participant already exists"))
	assert.Equal(t, "Not Found", pages.Sentence("Not Found"))
	assert.Equal(t, "Équipe absent", pages.Sentence("équipe absent"))
	assert.Equal(t, "", pages.Sentence(""))
}
