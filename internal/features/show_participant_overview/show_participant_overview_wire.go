package show_participant_overview

import (
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

const (
	participantNameParam = "name"
	callsPageParam       = "calls_page"
	calledByPageParam    = "called_by_page"

	showParticipantOverviewTemplate = "show_participant_overview.html"
)

type ShowParticipantOverviewPage struct {
	Header              *model.ParticipantHeader
	ParticipantURL      string
	ParticipantTab      string
	Rows                []EnvironmentRow
	DeletedEnvironments []DeletedEnvironmentRow
	Calls               []Provider
	CallsPager          pages.Pager
	CalledBy            []Consumer
	CalledByPager       pages.Pager
}

type EnvironmentRow struct {
	Environment    model.Environment
	State          string
	Label          string
	RunningVersion string
	CheckURL       string
	CheckedAt      time.Time
	BlockedSummary breakreport.Phrase
	Links          []repository.Link
	// DecommissionURL and ReactivationURL are empty where the action does not apply.
	DecommissionURL string
	ReactivationURL string
}

// DeletedEnvironmentRow is an environment deleted while the participant was decommissioned there.
type DeletedEnvironmentRow struct {
	Name            string
	Label           string
	ReactivationURL string
}

type Consumer struct {
	Name string
	URL  string
}

func newShowParticipantOverviewPage(output ShowParticipantOverviewOutput, callsPager, calledByPager pages.Pager) ShowParticipantOverviewPage {
	page := ShowParticipantOverviewPage{
		Header:         output.Header,
		ParticipantURL: pages.ParticipantURL(output.Header.Participant.Name),
		ParticipantTab: "overview",
		Calls:          make([]Provider, 0, len(output.Calls)),
		CallsPager:     callsPager,
		CalledBy:       make([]Consumer, 0, len(output.CalledBy)),
		CalledByPager:  calledByPager,
	}

	reactivationURLs := map[int64]string{}
	for _, decommission := range output.Decommissions {
		reactivationURL := pages.ReactivationURL(output.Header.Participant.Name, decommission.ID)
		if decommission.EnvironmentID.Valid {
			reactivationURLs[decommission.EnvironmentID.Int64] = reactivationURL
			continue
		}
		page.DeletedEnvironments = append(page.DeletedEnvironments, DeletedEnvironmentRow{Name: decommission.EnvironmentName, Label: breakreport.ToCellLabel(model.CellDecommissioned), ReactivationURL: reactivationURL})
	}

	for _, state := range output.States {
		cellState := state.ToCellState()
		row := EnvironmentRow{Environment: state.Environment, State: pages.CellState(cellState), Label: breakreport.ToCellLabel(cellState), RunningVersion: state.RunningVersion, ReactivationURL: reactivationURLs[state.Environment.ID]}
		if state.CanDecommission {
			row.DecommissionURL = pages.DecommissionURL(output.Header.Participant.Name, state.Environment.ID)
		}
		if state.LatestCheck != nil {
			row.CheckURL = checkURL(state.LatestCheck.ID)
			row.CheckedAt = state.LatestCheck.CreatedAt
			row.BlockedSummary = breakreport.ToBlockedSummary(output.Breaking[state.LatestCheck.ID])
		}
		for _, link := range output.Links {
			if link.EnvironmentID == state.Environment.ID {
				row.Links = append(row.Links, link)
			}
		}
		page.Rows = append(page.Rows, row)
	}

	for _, provider := range output.Calls {
		if provider.Registered {
			provider.URL = pages.ParticipantURL(provider.Name)
		}
		page.Calls = append(page.Calls, provider)
	}

	for _, consumer := range output.CalledBy {
		page.CalledBy = append(page.CalledBy, Consumer{Name: consumer, URL: pages.ParticipantURL(consumer)})
	}

	return page
}

func checkURL(checkID int64) string {
	return "/checks/" + strconv.FormatInt(checkID, 10)
}

const (
	callsPageQuery    = "callsPage"
	calledByPageQuery = "calledByPage"

	ParticipantOverviewShownMessage = "participant overview shown"
	InvalidNameMessage              = "invalid name"
	InvalidCallsPageMessage         = "invalid callsPage"
	InvalidCalledByPageMessage      = "invalid calledByPage"
	ParticipantNotFoundMessage      = "participant not found"
	PageNotFoundMessage             = "page not found"
)

type ShowParticipantOverviewResponseBody struct {
	Message           string             `json:"message"`
	Participant       ParticipantBody    `json:"participant"`
	States            []StateBody        `json:"states"`
	Decommissions     []DecommissionBody `json:"decommissions"`
	Links             []LinkBody         `json:"links"`
	Calls             []ProviderBody     `json:"calls"`
	CallsPage         int64              `json:"callsPage"`
	CallsPageCount    int64              `json:"callsPageCount"`
	CallsTotal        int                `json:"callsTotal"`
	CalledBy          []string           `json:"calledBy"`
	CalledByPage      int64              `json:"calledByPage"`
	CalledByPageCount int64              `json:"calledByPageCount"`
	CalledByTotal     int                `json:"calledByTotal"`
}

type ParticipantBody struct {
	Name           string      `json:"name"`
	Decommissioned bool        `json:"decommissioned"`
	LatestVersion  null.String `json:"latestVersion"`
	PublishedAt    null.Time   `json:"publishedAt"`
	Calls          int         `json:"calls"`
	CalledBy       int         `json:"calledBy"`
	Environments   int         `json:"environments"`
	Versions       int         `json:"versions"`
	Deployments    int         `json:"deployments"`
	Checks         int         `json:"checks"`
}

type StateBody struct {
	Environment     EnvironmentBody `json:"environment"`
	State           string          `json:"state"`
	CanDecommission bool            `json:"canDecommission"`
	RunningVersion  string          `json:"runningVersion"`
	DeployedAt      *time.Time      `json:"deployedAt"`
	LatestCheck     *CheckBody      `json:"latestCheck"`
	Breaking        BreakingBody    `json:"breaking"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type DecommissionBody struct {
	ID               int64                         `json:"id"`
	Environment      DecommissionedEnvironmentBody `json:"environment"`
	DecommissionedAt time.Time                     `json:"decommissionedAt"`
}

// DecommissionedEnvironmentBody has a null ID once the environment was deleted.
type DecommissionedEnvironmentBody struct {
	ID   null.Int `json:"id"`
	Name string   `json:"name"`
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

type LinkBody struct {
	EnvironmentID int64  `json:"environmentId"`
	Label         string `json:"label"`
	Graph         string `json:"graph"`
}

type ProviderBody struct {
	Name       string `json:"name"`
	Registered bool   `json:"registered"`
	Graph      string `json:"graph,omitempty"`
}

func toShowParticipantOverviewResponseBody(output ShowParticipantOverviewOutput) ShowParticipantOverviewResponseBody {
	header := output.Header
	body := ShowParticipantOverviewResponseBody{
		Message: ParticipantOverviewShownMessage,
		Participant: ParticipantBody{
			Name:           header.Participant.Name,
			Decommissioned: header.Participant.Decommissioned,
			LatestVersion:  header.LatestVersion,
			PublishedAt:    header.PublishedAt,
			Calls:          header.Calls,
			CalledBy:       header.CalledBy,
			Environments:   header.Environments,
			Versions:       header.Versions,
			Deployments:    header.Deployments,
			Checks:         header.Checks,
		},
		States:        make([]StateBody, 0, len(output.States)),
		Decommissions: make([]DecommissionBody, 0, len(output.Decommissions)),
		Links:         make([]LinkBody, 0, len(output.Links)),
		Calls:         make([]ProviderBody, 0, len(output.Calls)),
		CallsTotal:    output.CallsTotal,
		CalledBy:      append([]string{}, output.CalledBy...),
		CalledByTotal: output.CalledByTotal,
	}
	for _, state := range output.States {
		body.States = append(body.States, toStateBody(state, output.Breaking))
	}
	for _, decommission := range output.Decommissions {
		body.Decommissions = append(body.Decommissions, DecommissionBody{
			ID:               decommission.ID,
			Environment:      DecommissionedEnvironmentBody{ID: decommission.EnvironmentID, Name: decommission.EnvironmentName},
			DecommissionedAt: decommission.DecommissionedAt,
		})
	}
	for _, link := range output.Links {
		body.Links = append(body.Links, LinkBody{EnvironmentID: link.EnvironmentID, Label: link.Label, Graph: link.Graph})
	}
	for _, provider := range output.Calls {
		body.Calls = append(body.Calls, toProviderBody(provider))
	}

	return body
}

func toProviderBody(provider Provider) ProviderBody {
	body := ProviderBody{Name: provider.Name, Registered: provider.Registered}
	if provider.URL != "" {
		body.Graph = provider.Name
	}

	return body
}

func toStateBody(state model.VersionState, breaking map[int64]model.BlockingCounterparts) StateBody {
	body := StateBody{
		Environment:     EnvironmentBody{ID: state.Environment.ID, Name: state.Environment.Name},
		State:           pages.CellStateValue(state.ToCellState()),
		CanDecommission: state.CanDecommission,
		RunningVersion:  state.RunningVersion,
		Breaking:        BreakingBody{Breaks: []string{}, NeedsDeployed: []string{}},
	}
	if !state.DeployedAt.IsZero() {
		body.DeployedAt = &state.DeployedAt
	}
	if state.LatestCheck != nil {
		body.LatestCheck = &CheckBody{ID: state.LatestCheck.ID, Deployable: state.LatestCheck.Deployable, CreatedAt: state.LatestCheck.CreatedAt}
		body.Breaking.Breaks = append(body.Breaking.Breaks, breaking[state.LatestCheck.ID].Breaks...)
		body.Breaking.NeedsDeployed = append(body.Breaking.NeedsDeployed, breaking[state.LatestCheck.ID].NeedsDeployed...)
	}

	return body
}
