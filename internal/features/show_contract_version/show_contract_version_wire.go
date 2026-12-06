package show_contract_version

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	participantNameParam = "name"
	versionParam         = "version"

	showContractVersionTemplate = "show_contract_version.html"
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
	Environment    model.Environment
	State          string
	RunningVersion string
	DeployedAt     time.Time
	CheckURL       string
	CheckedAt      time.Time
	Breaking       model.BlockingCounterparts
}

type ShownFile struct {
	Source string
	Lines  []string
}

func newShowContractVersionPage(output ShowContractVersionOutput) ShowContractVersionPage {
	page := ShowContractVersionPage{
		ContractVersion: output.ContractVersion,
		ParticipantURL:  participantURL(output.ContractVersion.ParticipantName),
		Files:           make([]ShownFile, 0, len(output.ContractVersion.Files)),
	}

	for _, state := range output.States {
		row := EnvironmentRow{Environment: state.Environment, State: versionStates[state.ToVersionPageState()], RunningVersion: state.RunningVersion, DeployedAt: state.DeployedAt}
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

func toLines(content string) []string {
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}
