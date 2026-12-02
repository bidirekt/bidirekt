package show_contract_version

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/broker/internal/model"
)

const (
	participantNameParam = "name"
	versionParam         = "version"

	showContractVersionTemplate = "show_contract_version.html"

	deepestIndent = 24
)

var versionStates = map[model.VersionPageState]string{
	model.VersionDeployedNow: "ok",
	model.VersionBlocked:     "bad",
	model.VersionReady:       "ready",
	model.VersionNotDeployed: "was",
	model.VersionNotAsked:    "none",
}

type ShowContractVersionPage struct {
	ContractVersion *model.ContractVersion
	ParticipantURL  string
	Rows            []EnvironmentRow
	Files           []ShownFile
}

type EnvironmentRow struct {
	Environment model.Environment
	State       string
	DeployedAt  time.Time
	CheckURL    string
	CheckedAt   time.Time
	Breaking    model.BlockingCounterparts
}

type ShownFile struct {
	Source string
	Lines  []ShownLine
}

type ShownLine struct {
	Indent      int
	Indentation string
	Text        string
}

func newShowContractVersionPage(output ShowContractVersionOutput) ShowContractVersionPage {
	page := ShowContractVersionPage{
		ContractVersion: output.ContractVersion,
		ParticipantURL:  participantURL(output.ContractVersion.ParticipantName),
		Files:           make([]ShownFile, 0, len(output.ContractVersion.Files)),
	}

	for _, state := range output.States {
		row := EnvironmentRow{Environment: state.Environment, State: versionStates[state.ToVersionPageState()], DeployedAt: state.DeployedAt}
		if state.LatestCheck != nil {
			row.CheckURL = checkURL(state.LatestCheck.ID)
			row.CheckedAt = state.LatestCheck.CreatedAt
			row.Breaking = output.Breaking[state.LatestCheck.ID]
		}
		page.Rows = append(page.Rows, row)
	}

	for _, file := range output.ContractVersion.Files {
		page.Files = append(page.Files, ShownFile{Source: file.Source, Lines: toLines(file.Content)})
	}

	return page
}

func checkURL(checkID int64) string {
	return "/checks/" + strconv.FormatInt(checkID, 10)
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

func toLines(content string) []ShownLine {
	texts := strings.SplitAfter(content, "\n")
	if texts[len(texts)-1] == "" {
		texts = texts[:len(texts)-1]
	}

	lines := make([]ShownLine, 0, len(texts))
	for _, text := range texts {
		indent := min(len(text)-len(strings.TrimLeft(text, " ")), deepestIndent)
		lines = append(lines, ShownLine{Indent: indent, Indentation: text[:indent], Text: text[indent:]})
	}

	return lines
}
