package show_compatibility

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	tabParam         = "tab"
	environmentParam = "environment"
	nameParam        = "name"
	openParam        = "open"
	pageParam        = "page"

	showCompatibilityTemplate = "show_compatibility.html"
)

var tabLabels = map[Tab]string{
	TabAttention: "Needs attention",
	TabBlocked:   "Blocked",
	TabReady:     "Can deploy",
	TabAll:       "All",
}

var unfilteredNothingListed = map[Tab]string{
	TabAttention: "Nothing needs attention: every newest version is deployed or not checked yet.",
	TabBlocked:   "Nothing is blocked: no newest version's latest check found breaks.",
	TabReady:     "Nothing can deploy: no newest version waits with a passing check.",
}

var filteredNothingListed = map[Tab]string{
	TabAttention: "needs attention",
	TabBlocked:   "is blocked",
	TabReady:     "can deploy",
}

type ShowCompatibilityPage struct {
	Tab              Tab
	Tabs             []pages.TabLink
	Environments     []model.Environment
	Environment      *model.Environment
	Name             string
	Columns          []model.Environment
	Span             int
	Rows             []Row
	NothingPublished bool
	NothingListed    string
	Pager            pages.Pager
}

type Row struct {
	Name           string
	ParticipantURL string
	Version        string
	VersionURL     string
	ToggleURL      string
	Open           bool
	Cells          []Cell
	Counterparts   []CounterpartRow
	Uncompared     []breakreport.Phrase
}

type Cell struct {
	Environment    model.Environment
	State          string
	Label          string
	RunningVersion string
	CheckURL       string
	CheckedAt      time.Time
	BlockedSummary breakreport.Phrase
}

type CounterpartRow struct {
	ParticipantID  null.Int
	Name           string
	ParticipantURL string
	Role           model.CounterpartRole
	Cells          []CounterpartCell
}

// counterpartKey keeps a deleted counterpart, known only by its name, apart from a new participant of that name.
type counterpartKey struct {
	participantID int64
	name          string
}

type CounterpartCell struct {
	Environment model.Environment
	Checked     bool
	CheckURL    string
	Deployable  bool
	Label       string
}

func newShowCompatibilityPage(input ShowCompatibilityInput, output ShowCompatibilityOutput, pager pages.Pager) ShowCompatibilityPage {
	page := ShowCompatibilityPage{
		Tab:              input.Tab,
		Environments:     output.Environments,
		Environment:      output.Environment,
		Name:             input.Name,
		Columns:          output.Columns,
		Span:             len(output.Columns) + 2,
		NothingPublished: output.Counts[TabAll] == 0 && input.Name == "",
		NothingListed:    nothingListedText(input, output.Environment),
		Pager:            pager,
	}

	for _, tab := range tabs {
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   tabLabels[tab],
			URL:     compatibilityURL(tab, output.Environment, input.Name, "", 1),
			Count:   output.Counts[tab],
			Current: tab == input.Tab,
		})
	}

	for _, matrixRow := range output.Rows {
		name := matrixRow.Participant.Name
		row := Row{
			Name:           name,
			ParticipantURL: pages.ParticipantURL(name),
			Version:        matrixRow.Version,
			VersionURL:     pages.VersionURL(name, matrixRow.Version),
			ToggleURL:      compatibilityURL(input.Tab, output.Environment, input.Name, name, input.Page),
			Open:           name == input.Open,
		}
		if row.Open {
			row.ToggleURL = compatibilityURL(input.Tab, output.Environment, input.Name, "", input.Page)
			row.Counterparts = toCounterpartRows(matrixRow, output.Reports)
			row.Uncompared = uncomparedEnvironments(matrixRow, output.Reports)
		}
		for _, state := range matrixRow.Cells {
			row.Cells = append(row.Cells, toCell(state, output.Breaking))
		}
		page.Rows = append(page.Rows, row)
	}

	return page
}

func nothingListedText(input ShowCompatibilityInput, environment *model.Environment) string {
	if input.Tab == TabAll {
		return `No participant matches "` + input.Name + `".`
	}

	if input.Name == "" && environment == nil {
		return unfilteredNothingListed[input.Tab]
	}

	text := "No participant"
	if input.Name != "" {
		text += ` matching "` + input.Name + `"`
	}
	text += " " + filteredNothingListed[input.Tab]
	if environment != nil {
		text += " in " + environment.Name
	}

	return text + "."
}

func toCell(state model.VersionState, breaking map[int64]model.BlockingCounterparts) Cell {
	cellState := state.ToCellState()
	cell := Cell{Environment: state.Environment, State: pages.CellState(cellState), Label: breakreport.ToCellLabel(cellState), RunningVersion: state.RunningVersion}
	if state.LatestCheck == nil {
		return cell
	}

	cell.CheckURL = checkURL(state.LatestCheck.ID)
	cell.CheckedAt = state.LatestCheck.CreatedAt
	cell.BlockedSummary = breakreport.ToBlockedSummary(breaking[state.LatestCheck.ID])

	return cell
}

func toCounterpartRows(matrixRow MatrixRow, reports map[int64]breakreport.StoredReport) []CounterpartRow {
	rowsByCounterpart := map[counterpartKey]*CounterpartRow{}
	for i, state := range matrixRow.Cells {
		if state.LatestCheck == nil {
			continue
		}

		report := reports[state.LatestCheck.ID]
		for _, counterpart := range report.Counterparts {
			key := toCounterpartKey(counterpart)
			row, seen := rowsByCounterpart[key]
			if !seen {
				row = &CounterpartRow{ParticipantID: counterpart.ParticipantID, Name: counterpart.Name, Cells: make([]CounterpartCell, len(matrixRow.Cells))}
				for j, cell := range matrixRow.Cells {
					row.Cells[j].Environment = cell.Environment
				}
				rowsByCounterpart[key] = row
			}
			if counterpart.Registered {
				row.ParticipantURL = pages.ParticipantURL(counterpart.CurrentName.String)
			}
			row.Role = row.Role.MergedWith(counterpart.Role)
			row.Cells[i] = CounterpartCell{
				Environment: state.Environment,
				Checked:     true,
				CheckURL:    checkURL(state.LatestCheck.ID),
				Deployable:  counterpart.Deployable,
				Label:       counterpart.Label,
			}
		}
	}

	rows := make([]CounterpartRow, 0, len(rowsByCounterpart))
	for _, row := range rowsByCounterpart {
		rows = append(rows, *row)
	}
	slices.SortFunc(rows, func(a, b CounterpartRow) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), compareNullLast(a.ParticipantID, b.ParticipantID))
	})

	return rows
}

func toCounterpartKey(counterpart breakreport.Counterpart) counterpartKey {
	if counterpart.ParticipantID.Valid {
		return counterpartKey{participantID: counterpart.ParticipantID.Int64}
	}

	return counterpartKey{name: counterpart.Name}
}

func compareNullLast(a, b null.Int) int {
	switch {
	case a.Valid && b.Valid:
		return cmp.Compare(a.Int64, b.Int64)
	case a.Valid:
		return -1
	case b.Valid:
		return 1
	}

	return 0
}

func uncomparedEnvironments(matrixRow MatrixRow, reports map[int64]breakreport.StoredReport) []breakreport.Phrase {
	var uncompared []breakreport.Phrase
	for _, state := range matrixRow.Cells {
		if state.LatestCheck != nil && len(reports[state.LatestCheck.ID].Counterparts) == 0 {
			uncompared = append(uncompared, breakreport.ToNothingToCompare(state.Environment.Name))
		}
	}

	return uncompared
}

func compatibilityURL(tab Tab, environment *model.Environment, name, open string, page int64) string {
	query := url.Values{tabParam: {string(tab)}}
	if environment != nil {
		query.Set(environmentParam, strconv.FormatInt(environment.ID, 10))
	}
	if name != "" {
		query.Set(nameParam, name)
	}
	if open != "" {
		query.Set(openParam, open)
	}
	if page > 1 {
		query.Set(pageParam, strconv.FormatInt(page, 10))
	}

	return "/compatibility?" + query.Encode()
}

func checkURL(checkID int64) string {
	return "/checks/" + strconv.FormatInt(checkID, 10)
}

const (
	CompatibilityShownMessage  = "compatibility shown"
	InvalidTabMessage          = "invalid tab"
	InvalidEnvironmentMessage  = "invalid environment"
	InvalidPageMessage         = "invalid page"
	EnvironmentNotFoundMessage = "environment not found"
	PageNotFoundMessage        = "page not found"
)

type ShowCompatibilityResponseBody struct {
	Message      string            `json:"message"`
	Tab          Tab               `json:"tab"`
	Environments []EnvironmentBody `json:"environments"`
	Environment  *EnvironmentBody  `json:"environment"`
	Columns      []EnvironmentBody `json:"columns"`
	Counts       CountsBody        `json:"counts"`
	Rows         []RowBody         `json:"rows"`
	Page         int64             `json:"page"`
	PageCount    int64             `json:"pageCount"`
	Total        int               `json:"total"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type CountsBody struct {
	Attention int `json:"attention"`
	Blocked   int `json:"blocked"`
	Ready     int `json:"ready"`
	All       int `json:"all"`
}

type RowBody struct {
	Participant string     `json:"participant"`
	Version     string     `json:"version"`
	Cells       []CellBody `json:"cells"`
}

type CellBody struct {
	Environment    EnvironmentBody          `json:"environment"`
	State          string                   `json:"state"`
	Label          string                   `json:"label"`
	RunningVersion string                   `json:"runningVersion"`
	DeployedAt     *time.Time               `json:"deployedAt"`
	LatestCheck    *CheckBody               `json:"latestCheck"`
	Breaking       breakreport.BreakingBody `json:"breaking"`
	Report         *ReportBody              `json:"report"`
}

type CheckBody struct {
	ID         int64     `json:"id"`
	Deployable bool      `json:"deployable"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ReportBody struct {
	Stored       bool              `json:"stored"`
	Breaks       int               `json:"breaks"`
	Counterparts []CounterpartBody `json:"counterparts"`
}

type CounterpartBody struct {
	Name        string                `json:"name"`
	CurrentName null.String           `json:"currentName"`
	Role        model.CounterpartRole `json:"role"`
	Version     string                `json:"version"`
	Registered  bool                  `json:"registered"`
	Deployable  bool                  `json:"deployable"`
	Label       string                `json:"label"`
	Breaks      int                   `json:"breaks"`
}

func toShowCompatibilityResponseBody(tab Tab, page, pageCount int64, output ShowCompatibilityOutput) ShowCompatibilityResponseBody {
	body := ShowCompatibilityResponseBody{
		Message:      CompatibilityShownMessage,
		Tab:          tab,
		Environments: toEnvironmentBodies(output.Environments),
		Columns:      toEnvironmentBodies(output.Columns),
		Counts: CountsBody{
			Attention: output.Counts[TabAttention],
			Blocked:   output.Counts[TabBlocked],
			Ready:     output.Counts[TabReady],
			All:       output.Counts[TabAll],
		},
		Rows:      make([]RowBody, 0, len(output.Rows)),
		Page:      page,
		PageCount: pageCount,
		Total:     output.Total,
	}
	if output.Environment != nil {
		environment := toEnvironmentBody(*output.Environment)
		body.Environment = &environment
	}
	for _, row := range output.Rows {
		rowBody := RowBody{Participant: row.Participant.Name, Version: row.Version, Cells: make([]CellBody, 0, len(row.Cells))}
		for _, cell := range row.Cells {
			rowBody.Cells = append(rowBody.Cells, toCellBody(cell, output))
		}
		body.Rows = append(body.Rows, rowBody)
	}

	return body
}

func toCellBody(cell model.VersionState, output ShowCompatibilityOutput) CellBody {
	body := CellBody{
		Environment:    toEnvironmentBody(cell.Environment),
		State:          pages.CellStateValue(cell.ToCellState()),
		Label:          breakreport.ToCellLabel(cell.ToCellState()),
		RunningVersion: cell.RunningVersion,
		Breaking:       breakreport.ToBreakingBody(model.BlockingCounterparts{}),
	}
	if !cell.DeployedAt.IsZero() {
		body.DeployedAt = &cell.DeployedAt
	}
	if cell.LatestCheck == nil {
		return body
	}

	body.LatestCheck = &CheckBody{ID: cell.LatestCheck.ID, Deployable: cell.LatestCheck.Deployable, CreatedAt: cell.LatestCheck.CreatedAt}
	breaking := output.Breaking[cell.LatestCheck.ID]
	body.Breaking = breakreport.ToBreakingBody(breaking)
	if report, opened := output.Reports[cell.LatestCheck.ID]; opened {
		body.Report = toReportBody(report)
	}

	return body
}

func toReportBody(report breakreport.StoredReport) *ReportBody {
	body := &ReportBody{Stored: report.Stored, Breaks: report.Breaks, Counterparts: make([]CounterpartBody, 0, len(report.Counterparts))}
	for _, counterpart := range report.Counterparts {
		body.Counterparts = append(body.Counterparts, CounterpartBody{
			Name:        counterpart.Name,
			CurrentName: counterpart.CurrentName,
			Role:        counterpart.Role,
			Version:     counterpart.Version,
			Registered:  counterpart.Registered,
			Deployable:  counterpart.Deployable,
			Label:       counterpart.Label,
			Breaks:      counterpart.Breaks,
		})
	}

	return body
}

func toEnvironmentBodies(environments []model.Environment) []EnvironmentBody {
	bodies := make([]EnvironmentBody, 0, len(environments))
	for _, environment := range environments {
		bodies = append(bodies, toEnvironmentBody(environment))
	}

	return bodies
}

func toEnvironmentBody(environment model.Environment) EnvironmentBody {
	return EnvironmentBody{ID: environment.ID, Name: environment.Name}
}
