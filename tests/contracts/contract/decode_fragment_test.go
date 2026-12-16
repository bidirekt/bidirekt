package contract_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
)

func TestDecodeFragment_KeepsNumericKeysAsWritten(t *testing.T) {
	fragment, err := contract.DecodeFragment("api.yaml", "responses:\n  0200: Pet\n  0o310: Pet\n  200: Pet\n  200.0: Pet\n")

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"responses": map[string]any{
		"0200":  "Pet",
		"0o310": "Pet",
		"200":   "Pet",
		"200.0": "Pet",
	}}, fragment.Document)
}

func TestDecodeFragment_IgnoresLeadingByteOrderMark(t *testing.T) {
	tests := map[string]string{
		"api.json": "\ufeff{\"contract\": \"bidirekt\", \"participant\": \"petstore\"}",
		"api.yaml": "\ufeffcontract: bidirekt\nparticipant: petstore\n",
	}

	for source, content := range tests {
		t.Run(source, func(t *testing.T) {
			fragment, err := contract.DecodeFragment(source, content)

			require.NoError(t, err)
			assert.Equal(t, contract.Fragment{
				Source:   source,
				Document: map[string]any{"contract": "bidirekt", "participant": "petstore"},
			}, fragment)
		})
	}
}

func TestDecodeRoot_IgnoresLeadingByteOrderMark(t *testing.T) {
	tests := map[string]string{
		"openapi.json": "\ufeff{\"openapi\": \"3.1.0\"}",
		"openapi.yaml": "\ufeffopenapi: 3.1.0\n",
	}

	for source, content := range tests {
		t.Run(source, func(t *testing.T) {
			root, err := contract.DecodeRoot(source, content)

			require.NoError(t, err)
			assert.Equal(t, map[string]any{"openapi": "3.1.0"}, root)
		})
	}
}

func TestDecodeDocument_KeepsNumericKeysAsWritten(t *testing.T) {
	var document struct {
		Responses map[string]string `yaml:"responses"`
	}

	err := contract.DecodeDocument("openapi.yaml", "responses:\n  0200: Pet\n  200: Pet\n", &document)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"0200": "Pet", "200": "Pet"}, document.Responses)
}

func TestDecodeDocument_RefusesAnchorsAndAliases_AsDecodeFragmentDoes(t *testing.T) {
	content := "responses: &statuses\n  200: Pet\ncopy: *statuses\n"
	document := map[string]any{"kept": true}

	_, fragmentErr := contract.DecodeFragment("openapi.yaml", content)
	err := contract.DecodeDocument("openapi.yaml", content, &document)

	assert.EqualError(t, err, "malformed contract file: openapi.yaml: anchors and aliases are not supported")
	assert.Equal(t, fragmentErr, err)
	assert.Equal(t, map[string]any{"kept": true}, document)
}

func TestDecodeRoot_TakesAnchorsAndAliases(t *testing.T) {
	root, err := contract.DecodeRoot("openapi.yaml", "openapi: &version 3.1.0\ncopy: *version\n")

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"openapi": "3.1.0", "copy": "3.1.0"}, root)
}

func TestDecodeDocument_AnEmptyFile_LeavesTheDocumentAsItIs(t *testing.T) {
	document := map[string]any{"kept": true}

	require.NoError(t, contract.DecodeDocument("openapi.yaml", "  \n", &document))
	assert.Equal(t, map[string]any{"kept": true}, document)
}

func TestDecodeDocument_IgnoresLeadingByteOrderMark(t *testing.T) {
	tests := map[string]string{
		"openapi.json": "\ufeff{\"openapi\": \"3.1.0\"}",
		"openapi.yaml": "\ufeffopenapi: 3.1.0\n",
	}

	for source, content := range tests {
		t.Run(source, func(t *testing.T) {
			var document map[string]any

			err := contract.DecodeDocument(source, content, &document)

			require.NoError(t, err)
			assert.Equal(t, map[string]any{"openapi": "3.1.0"}, document)
		})
	}
}
