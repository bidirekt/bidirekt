package descriptor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
)

func TestServiceName_RequiresSnakeCase(t *testing.T) {
	subject := descriptor.Map(descriptor.ServiceName, descriptor.Object(descriptor.Fields{}))

	violations := descriptor.Validate(subject, map[string]any{"Billing-API": nil, "billing_api": nil}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "service.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "Billing-API", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "Billing-API", "error": "must be lowercase letters and digits, words joined by _ or -"}, violations[0].Details)
}

func TestSchemaType_AcceptsEveryAllowedType(t *testing.T) {
	for _, allowed := range []string{"object", "array", "map", "string", "integer", "float", "number", "boolean", "enum", "union", "any"} {
		assert.Empty(t, descriptor.Validate(descriptor.CoreVocabulary().Type(), allowed, "api.yaml"), allowed)
	}
}

func TestSchemaType_RejectsATypeOutsideTheSet(t *testing.T) {
	violations := descriptor.Validate(descriptor.CoreVocabulary().Type(), "decimal", "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.invalid_type", violations[0].ErrorCode)
	assert.Equal(t, map[string]any{
		"value":   "decimal",
		"allowed": "object, array, map, string, integer, float, number, boolean, enum, union, any",
	}, violations[0].Details)
}

func TestFlag_RequiresABoolean(t *testing.T) {
	violations := descriptor.Validate(descriptor.Flag, "maybe", "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, map[string]any{"expected": "boolean", "got": "string"}, violations[0].Details)
}

func TestPropertyName_RejectsASemicolonInAnyPosition(t *testing.T) {
	subject := descriptor.Map(descriptor.PropertyName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{";y", "x;y", "y;"} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
			assert.Equal(t, name, violations[0].Path)
			assert.Equal(t, map[string]any{"key": name, "error": `must not contain ";" or control characters`}, violations[0].Details)
		})
	}
}

func TestPropertyName_AcceptsReservedPathCharacters(t *testing.T) {
	subject := descriptor.Map(descriptor.PropertyName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{".name", "user.name", "name.", "[tags", "tags[]", "a]b", "a{b", "pets}", "card(x)", "a)b", `say "hi"`, `back\slash`} {
		assert.Empty(t, descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml"), name)
	}
}

func TestPropertyName_RejectsAnEmptyName(t *testing.T) {
	subject := descriptor.Map(descriptor.PropertyName, descriptor.Object(descriptor.Fields{}))

	violations := descriptor.Validate(subject, map[string]any{"": nil}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "", "error": "must not be empty"}, violations[0].Details)
}

func TestPropertyName_RejectsControlCharacters(t *testing.T) {
	subject := descriptor.Map(descriptor.PropertyName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{"a\x00b", "a\tb"} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "property.name_syntax", violations[0].ErrorCode)
			assert.Equal(t, name, violations[0].Path)
			assert.Equal(t, map[string]any{"key": name, "error": `must not contain ";" or control characters`}, violations[0].Details)
		})
	}
}

func TestPropertyName_AcceptsNamesFromRealBodies(t *testing.T) {
	subject := descriptor.Map(descriptor.PropertyName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{"content-type", "@type", "$ref", "first name", "petId", "*"} {
		assert.Empty(t, descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml"), name)
	}
}

func TestSchemaName_RejectsASemicolonInAnyPosition(t *testing.T) {
	subject := descriptor.Map(descriptor.SchemaName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{";Pet", "Pet;v2", "Pet;"} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
			assert.Equal(t, name, violations[0].Path)
			assert.Equal(t, map[string]any{"key": name, "error": `must not contain ";" or control characters`}, violations[0].Details)
		})
	}
}

func TestSchemaName_AcceptsReservedPathCharacters(t *testing.T) {
	subject := descriptor.Map(descriptor.SchemaName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{".Pet", "com.acme.Card", "Pet.", "[Pets", "Pets[]", "Pet]s", "Pet{s", "Pets}", "Pet(v2)", "Pet)"} {
		assert.Empty(t, descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml"), name)
	}
}

func TestSchemaName_RejectsAnEmptyName(t *testing.T) {
	subject := descriptor.Map(descriptor.SchemaName, descriptor.Object(descriptor.Fields{}))

	violations := descriptor.Validate(subject, map[string]any{"": nil}, "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
	assert.Equal(t, "", violations[0].Path)
	assert.Equal(t, map[string]any{"key": "", "error": "must not be empty"}, violations[0].Details)
}

func TestSchemaName_RejectsControlCharacters(t *testing.T) {
	subject := descriptor.Map(descriptor.SchemaName, descriptor.Object(descriptor.Fields{}))

	for _, name := range []string{"Pet\x00", "Pet\tv2"} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(subject, map[string]any{name: nil}, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.name_syntax", violations[0].ErrorCode)
			assert.Equal(t, name, violations[0].Path)
			assert.Equal(t, map[string]any{"key": name, "error": `must not contain ";" or control characters`}, violations[0].Details)
		})
	}
}

func TestSchemaName_AcceptsUnderscoreAndHyphen(t *testing.T) {
	subject := descriptor.Map(descriptor.SchemaName, descriptor.Object(descriptor.Fields{}))

	violations := descriptor.Validate(subject, map[string]any{"Pet_V2": nil, "pet-record": nil}, "api.yaml")

	assert.Empty(t, violations)
}

const descriptionSyntaxError = "must be ASCII letters and digits, with single spaces between words"

func TestDescription_RejectsPunctuation(t *testing.T) {
	for _, description := range []string{"In kilograms, rounded", "In kilograms.", "the pet's age", "e-mail address"} {
		t.Run(description, func(t *testing.T) {
			violations := descriptor.Validate(descriptor.Description, description, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.description_syntax", violations[0].ErrorCode)
			assert.Equal(t, map[string]any{"value": description, "error": descriptionSyntaxError}, violations[0].Details)
		})
	}
}

func TestDescription_RejectsSpacingOtherThanSingleSpacesBetweenWords(t *testing.T) {
	for name, description := range map[string]string{
		"double space":   "In  kilograms",
		"leading space":  " In kilograms",
		"trailing space": "In kilograms ",
		"only a space":   " ",
		"tab":            "In\tkilograms",
		"line break":     "In kilograms\n",
	} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(descriptor.Description, description, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.description_syntax", violations[0].ErrorCode)
			assert.Equal(t, map[string]any{"value": description, "error": descriptionSyntaxError}, violations[0].Details)
		})
	}
}

func TestDescription_RejectsNonASCIICharacters(t *testing.T) {
	for name, description := range map[string]string{
		"accented letter":    "naïve owner",
		"non-breaking space": "In kilograms",
		"full-width digits":  "１２３",
	} {
		t.Run(name, func(t *testing.T) {
			violations := descriptor.Validate(descriptor.Description, description, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "schema.description_syntax", violations[0].ErrorCode)
			assert.Equal(t, map[string]any{"value": description, "error": descriptionSyntaxError}, violations[0].Details)
		})
	}
}

func TestDescription_RejectsAnEmptyDescription(t *testing.T) {
	violations := descriptor.Validate(descriptor.Description, "", "api.yaml")

	require.Len(t, violations, 1)
	assert.Equal(t, "schema.description_syntax", violations[0].ErrorCode)
	assert.Equal(t, map[string]any{"value": "", "error": "must not be empty"}, violations[0].Details)
}

func TestDescription_AcceptsASCIILettersAndDigitsWithSingleSpaces(t *testing.T) {
	for _, description := range []string{"In kilograms", "who walks the pet", "HTTP 2 status", "plain text", "yes", "true", "null", "123", "0x1F"} {
		assert.Empty(t, descriptor.Validate(descriptor.Description, description, "api.yaml"), description)
	}
}

func TestDescription_NullCountsAsAbsent(t *testing.T) {
	violations := descriptor.Validate(descriptor.Description, nil, "api.yaml")

	assert.Empty(t, violations)
}

func TestDescription_RejectsANonStringAsInvalidKind(t *testing.T) {
	for kind, description := range map[string]any{
		"integer":  uint64(123),
		"boolean":  true,
		"sequence": []any{"In kilograms"},
	} {
		t.Run(kind, func(t *testing.T) {
			violations := descriptor.Validate(descriptor.Description, description, "api.yaml")

			require.Len(t, violations, 1)
			assert.Equal(t, "value.invalid_kind", violations[0].ErrorCode)
			assert.Equal(t, map[string]any{"expected": "string", "got": kind}, violations[0].Details)
		})
	}
}
