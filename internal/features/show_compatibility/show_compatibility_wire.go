package show_compatibility

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/broker/internal/components/breakreport"
	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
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
	TabReady:     "Ready to deploy",
	TabAll:       "All",
}

var unfilteredNothingListed = map[Tab]string{
	TabAttention: "Nothing needs attention: every newest version is deployed or not yet asked.",
	TabBlocked:   "Nothing is blocked: no newest version's latest check said no.",
	TabReady:     "Nothing is ready to deploy: no newest version waits with a yes.",
}

var filteredNothingListed = map[Tab]string{
	TabAttention: "needs attention",
	TabBlocked:   "is blocked",
	TabReady:     "is ready to deploy",
}

var cellStates = map[model.CellState]string{
	model.CellUpToDate: "ok",
	model.CellBlocked:  "bad",
	model.CellReady:    "ready",
	model.CellNotAsked: "none",
}

type ShowCompatibilityPage struct {
	Tab              Tab
	Tabs             []TabLink
	Environments     []model.Environment
	Environment      *model.Environment
	Name             string
	Columns          int
	Rows             []Row
	NothingPublished bool
	NothingListed    string
	Pager            pages.Pager
}

type TabLink struct {
	Label   string
	URL     string
	Count   int
	Current bool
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
	Uncompared     []string
}

type Cell struct {
	Environment model.Environment
	State       string
	CheckURL    string
	CheckedAt   time.Time
	Breaking    []string
}

type CounterpartRow struct {
	Name           string
	ParticipantURL string
	Role           model.CounterpartRole
	Cells          []CounterpartCell
}

type CounterpartCell struct {
	Environment model.Environment
	Checked     bool
	CheckURL    string
	Deployable  bool
	Stored      bool
	Breaks      int
}

func newShowCompatibilityPage(input ShowCompatibilityInput, output ShowCompatibilityOutput, pager pages.Pager) ShowCompatibilityPage {
	page := ShowCompatibilityPage{
		Tab:              input.Tab,
		Environments:     output.Environments,
		Environment:      output.Environment,
		Name:             input.Name,
		Columns:          len(output.Environments) + 2,
		NothingPublished: output.Counts[TabAll] == 0 && input.Name == "",
		NothingListed:    nothingListedText(input, output.Environment),
		Pager:            pager,
	}

	for _, tab := range tabs {
		page.Tabs = append(page.Tabs, TabLink{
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
			ParticipantURL: participantURL(name),
			Version:        matrixRow.Version,
			VersionURL:     versionURL(name, matrixRow.Version),
			ToggleURL:      compatibilityURL(input.Tab, output.Environment, input.Name, name, input.Page),
			Open:           name == input.Open,
		}
		if row.Open {
			row.ToggleURL = compatibilityURL(input.Tab, output.Environment, input.Name, "", input.Page)
			row.Counterparts = toCounterpartRows(matrixRow, output.Reports)
			row.Uncompared = uncomparedEnvironments(matrixRow, output.Reports)
		}
		for _, state := range matrixRow.Cells {
			row.Cells = append(row.Cells, toCell(state, output.Reports))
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

func toCell(state model.VersionState, reports map[int64]breakreport.Report) Cell {
	cell := Cell{Environment: state.Environment, State: cellStates[state.ToCellState()]}
	if state.LatestCheck == nil {
		return cell
	}

	cell.CheckURL = checkURL(state.LatestCheck.ID)
	cell.CheckedAt = state.LatestCheck.CreatedAt
	if state.ToCellState() == model.CellBlocked {
		for _, counterpart := range reports[state.LatestCheck.ID].Counterparts {
			if !counterpart.Deployable {
				cell.Breaking = append(cell.Breaking, counterpart.Name)
			}
		}
	}

	return cell
}

func toCounterpartRows(matrixRow MatrixRow, reports map[int64]breakreport.Report) []CounterpartRow {
	rowsByName := map[string]*CounterpartRow{}
	for i, state := range matrixRow.Cells {
		if state.LatestCheck == nil {
			continue
		}

		report := reports[state.LatestCheck.ID]
		for _, counterpart := range report.Counterparts {
			row, seen := rowsByName[counterpart.Name]
			if !seen {
				row = &CounterpartRow{Name: counterpart.Name, Cells: make([]CounterpartCell, len(matrixRow.Cells))}
				for j, cell := range matrixRow.Cells {
					row.Cells[j].Environment = cell.Environment
				}
				rowsByName[counterpart.Name] = row
			}
			if counterpart.Registered {
				row.ParticipantURL = participantURL(counterpart.Name)
			}
			row.Role = row.Role.MergedWith(counterpart.Role)
			row.Cells[i] = CounterpartCell{
				Environment: state.Environment,
				Checked:     true,
				CheckURL:    checkURL(state.LatestCheck.ID),
				Deployable:  counterpart.Deployable,
				Stored:      report.Stored,
				Breaks:      counterpart.Breaks,
			}
		}
	}

	rows := make([]CounterpartRow, 0, len(rowsByName))
	for _, row := range rowsByName {
		rows = append(rows, *row)
	}
	slices.SortFunc(rows, func(a, b CounterpartRow) int { return strings.Compare(a.Name, b.Name) })

	return rows
}

func uncomparedEnvironments(matrixRow MatrixRow, reports map[int64]breakreport.Report) []string {
	var names []string
	for _, state := range matrixRow.Cells {
		if state.LatestCheck != nil && len(reports[state.LatestCheck.ID].Counterparts) == 0 {
			names = append(names, state.Environment.Name)
		}
	}

	return names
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

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

func versionURL(participantName, version string) string {
	if version == "" || version == "." || version == ".." {
		return ""
	}

	return participantURL(participantName) + "/versions/" + url.PathEscape(version)
}
