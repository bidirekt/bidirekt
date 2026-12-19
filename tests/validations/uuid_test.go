package validations_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/stretchr/testify/assert"
)

func TestUUID_AcceptsALowercaseHyphenatedUUID(t *testing.T) {
	assert.NoError(t, validations.UUID("0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"))
}

func TestUUID_RejectsAnythingElse(t *testing.T) {
	for name, value := range map[string]string{
		"empty":           "",
		"uppercase":       "0B7E5C2A-4F1D-4C8E-9A3B-6D2F1E0C9B8A",
		"without hyphens": "0b7e5c2a4f1d4c8e9a3b6d2f1e0c9b8a",
		"braced":          "{0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a}",
		"too short":       "0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8",
		"not hex":         "0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8z",
		"hyphen moved":    "0b7e5c2a4-f1d-4c8e-9a3b-6d2f1e0c9b8a",
		"a number":        "42",
	} {
		t.Run(name, func(t *testing.T) {
			assert.EqualError(t, validations.UUID(value), "must be a lowercase hyphenated UUID")
		})
	}
}
