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

const (
	ContractVersionShownMessage    = "contract version shown"
	InvalidNameMessage             = "invalid name"
	InvalidVersionMessage          = "invalid version"
	ContractVersionNotFoundMessage = "contract version not found"
)

var versionStateValues = map[model.VersionPageState]string{
	model.VersionDeployedNow: "deployed-now",
	model.VersionBlocked:     "blocked",
	model.VersionReady:       "ready",
	model.VersionNotDeployed: "not-deployed",
	model.VersionNotAsked:    "not-asked",
}

type ShowContractVersionResponseBody struct {
	Message     string               `json:"message"`
	Participant string               `json:"participant"`
	Version     string               `json:"version"`
	PublishedAt time.Time            `json:"publishedAt"`
	Newest      bool                 `json:"newest"`
	Files       []model.ContractFile `json:"files"`
	States      []StateBody          `json:"states"`
}

type StateBody struct {
	Environment    EnvironmentBody `json:"environment"`
	State          string          `json:"state"`
	RunningVersion string          `json:"runningVersion"`
	DeployedAt     *time.Time      `json:"deployedAt"`
	LatestCheck    *CheckBody      `json:"latestCheck"`
	Breaking       BreakingBody    `json:"breaking"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type CheckBody struct {
	ID         int64     `json:"id"`
	Deployable bool      `json:"deployable"`
	CreatedAt  time.Time `json:"createdAt"`
}

type BreakingBody struct {
	Breaks        []string `json:"breaks"`
	NeedsDeployed []string `json:"needsDeployed"`
}

func toShowContractVersionResponseBody(output ShowContractVersionOutput) ShowContractVersionResponseBody {
	contractVersion := output.ContractVersion
	body := ShowContractVersionResponseBody{
		Message:     ContractVersionShownMessage,
		Participant: contractVersion.ParticipantName,
		Version:     contractVersion.Version,
		PublishedAt: contractVersion.CreatedAt,
		Newest:      contractVersion.Newest,
		Files:       append([]model.ContractFile{}, contractVersion.Files...),
		States:      make([]StateBody, 0, len(output.States)),
	}
	for _, state := range output.States {
		stateBody := StateBody{
			Environment:    EnvironmentBody{ID: state.Environment.ID, Name: state.Environment.Name},
			State:          versionStateValues[state.ToVersionPageState()],
			RunningVersion: state.RunningVersion,
			Breaking:       BreakingBody{Breaks: []string{}, NeedsDeployed: []string{}},
		}
		if !state.DeployedAt.IsZero() {
			stateBody.DeployedAt = &state.DeployedAt
		}
		if state.LatestCheck != nil {
			stateBody.LatestCheck = &CheckBody{ID: state.LatestCheck.ID, Deployable: state.LatestCheck.Deployable, CreatedAt: state.LatestCheck.CreatedAt}
			stateBody.Breaking.Breaks = append(stateBody.Breaking.Breaks, output.Breaking[state.LatestCheck.ID].Breaks...)
			stateBody.Breaking.NeedsDeployed = append(stateBody.Breaking.NeedsDeployed, output.Breaking[state.LatestCheck.ID].NeedsDeployed...)
		}
		body.States = append(body.States, stateBody)
	}

	return body
}
