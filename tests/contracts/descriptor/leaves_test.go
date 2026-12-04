package descriptor_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
)

func TestString_AcceptsAString(t *testing.T) {
	violations := descriptor.Validate(descriptor.String(), "Pet", "api.yaml")

	assert.Empty(t, violations)
}

func TestString_NullCountsAsAbsent(t *testing.T) {
	violations := descriptor.Validate(descriptor.String(), nil, "api.yaml")

	assert.Empty(t, violations)
}

func TestString_RejectsAMapping(t *testing.T) {
	violations := descriptor.Validate(descriptor.String(), map[string]any{"x": "one"}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, "", violations[0].Path)
	assert.Equal(t, "api.yaml", violations[0].Source)
	assert.Equal(t, map[string]any{"expected": "string", "got": "mapping"}, violations[0].Details)
}

func withoutDigits(value string) error {
	if strings.ContainsAny(value, "0123456789") {
		return errors.New("must not contain digits")
	}

	return nil
}

func TestText_AcceptsTextThatPassesTheCheck(t *testing.T) {
	subject := descriptor.Text{ErrorCode: "text.digits", Check: withoutDigits}

	violations := descriptor.Validate(subject, "Pet", "api.yaml")

	assert.Empty(t, violations)
}

func TestText_RejectedTextComesWithTheValueAndTheCheckError(t *testing.T) {
	subject := descriptor.Object(descriptor.Fields{
		"name": descriptor.Text{ErrorCode: "text.digits", Check: withoutDigits},
	})

	violations := descriptor.Validate(subject, map[string]any{"name": "Pet2"}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "text.digits", violations[0].ErrorCode)
	assert.Equal(t, "name", violations[0].Path)
	assert.Equal(t, "api.yaml", violations[0].Source)
	assert.Equal(t, map[string]any{"value": "Pet2", "error": "must not contain digits"}, violations[0].Details)
}

func TestText_TheValueDetail_NamesTheDetailThatCarriesTheValue(t *testing.T) {
	subject := descriptor.Text{ErrorCode: "text.digits", Check: withoutDigits, ValueDetail: "name"}

	violations := descriptor.Validate(subject, "Pet2", "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, map[string]any{"name": "Pet2", "error": "must not contain digits"}, violations[0].Details)
}

func TestText_NullCountsAsAbsent(t *testing.T) {
	subject := descriptor.Text{ErrorCode: "text.digits", Check: withoutDigits}

	violations := descriptor.Validate(subject, nil, "api.yaml")

	assert.Empty(t, violations)
}

func TestText_RejectsANonStringAsInvalidKind(t *testing.T) {
	subject := descriptor.Text{ErrorCode: "text.digits", Check: withoutDigits}

	violations := descriptor.Validate(subject, uint64(2), "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, map[string]any{"expected": "string", "got": "integer"}, violations[0].Details)
}

func TestBool_AcceptsABoolean(t *testing.T) {
	violations := descriptor.Validate(descriptor.Bool(), true, "api.yaml")

	assert.Empty(t, violations)
}

func TestBool_RejectsAString(t *testing.T) {
	violations := descriptor.Validate(descriptor.Bool(), "nope", "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, map[string]any{"expected": "boolean", "got": "string"}, violations[0].Details)
}

func TestEnum_AcceptsAValueInTheSet(t *testing.T) {
	subject := descriptor.Enum{ErrorCode: "schema.invalid_type", Allowed: []string{"object", "array"}}

	violations := descriptor.Validate(subject, "array", "api.yaml")

	assert.Empty(t, violations)
}

func TestEnum_RejectsAValueOutsideTheSet(t *testing.T) {
	subject := descriptor.Object(descriptor.Fields{
		"type": descriptor.Enum{ErrorCode: "schema.invalid_type", Allowed: []string{"object", "array"}},
	})

	violations := descriptor.Validate(subject, map[string]any{"type": "number"}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.invalid_type", violations[0].ErrorCode)
	assert.Equal(t, "type", violations[0].Path)
	assert.Equal(t, map[string]any{"value": "number", "allowed": "object, array"}, violations[0].Details)
}

func TestEnum_JudgesAScalarByItsText(t *testing.T) {
	subject := descriptor.Enum{ErrorCode: "schema.invalid_type", Allowed: []string{"object", "200"}}

	assert.Empty(t, descriptor.Validate(subject, uint64(200), "api.yaml"))

	violations := descriptor.Validate(subject, true, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.invalid_type", violations[0].ErrorCode)
	assert.Equal(t, "true", violations[0].Details["value"])
}

func TestEnum_RejectsAMappingAsKind(t *testing.T) {
	subject := descriptor.Enum{ErrorCode: "schema.invalid_type", Allowed: []string{"object"}}

	violations := descriptor.Validate(subject, map[string]any{"x": "one"}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
	assert.Equal(t, map[string]any{"expected": "string", "got": "mapping"}, violations[0].Details)
}

func TestEnum_NullCountsAsAbsent(t *testing.T) {
	subject := descriptor.Enum{ErrorCode: "schema.invalid_type", Allowed: []string{"object"}}

	violations := descriptor.Validate(subject, nil, "api.yaml")

	assert.Empty(t, violations)
}
