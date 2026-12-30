package pages

import (
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
)

type ShownFile struct {
	Source string
	Lines  []string
}

func ToShownFiles(files []model.ContractFile) []ShownFile {
	shown := make([]ShownFile, 0, len(files))
	for _, file := range files {
		shown = append(shown, ShownFile{Source: file.Source, Lines: toLines(file.Content)})
	}

	return shown
}

func toLines(content string) []string {
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}
