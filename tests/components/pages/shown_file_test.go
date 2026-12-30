package pages_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/stretchr/testify/assert"
)

func TestToShownFilesSplitsEachFileIntoItsLines(t *testing.T) {
	shown := pages.ToShownFiles([]model.ContractFile{
		{Source: "a.yaml", Content: "one\n\ntwo\n"},
		{Source: "b.yaml", Content: "no newline at the end"},
		{Source: "empty.yaml", Content: ""},
	})

	assert.Equal(t, []pages.ShownFile{
		{Source: "a.yaml", Lines: []string{"one\n", "\n", "two\n"}},
		{Source: "b.yaml", Lines: []string{"no newline at the end"}},
		{Source: "empty.yaml", Lines: []string{}},
	}, shown)
}
