package show_participant_overview

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
	"github.com/bidirekt/broker/internal/repository"
)

const (
	participantNameParam = "name"
	callsPageParam       = "calls_page"
	calledByPageParam    = "called_by_page"

	showParticipantOverviewTemplate = "show_participant_overview.html"
)

var cellStates = map[model.CellState]string{
	model.CellUpToDate: "ok",
	model.CellBlocked:  "bad",
	model.CellReady:    "ready",
	model.CellNotAsked: "none",
}

type ShowParticipantOverviewPage struct {
	Header         *model.ParticipantHeader
	ParticipantURL string
	Rows           []EnvironmentRow
	Calls          []Provider
	CallsPager     pages.Pager
	CalledBy       []Consumer
	CalledByPager  pages.Pager
}

type EnvironmentRow struct {
	Environment model.Environment
	State       string
	CheckURL    string
	CheckedAt   time.Time
	Breaking    []string
	Links       []repository.Link
}

type Consumer struct {
	Name string
	URL  string
}

func newShowParticipantOverviewPage(output ShowParticipantOverviewOutput, callsPager, calledByPager pages.Pager) ShowParticipantOverviewPage {
	page := ShowParticipantOverviewPage{
		Header:         output.Header,
		ParticipantURL: participantURL(output.Header.Participant.Name),
		Calls:          make([]Provider, 0, len(output.Calls)),
		CallsPager:     callsPager,
		CalledBy:       make([]Consumer, 0, len(output.CalledBy)),
		CalledByPager:  calledByPager,
	}

	for _, state := range output.States {
		row := EnvironmentRow{Environment: state.Environment, State: cellStates[state.ToCellState()]}
		if state.LatestCheck != nil {
			row.CheckURL = checkURL(state.LatestCheck.ID)
			row.CheckedAt = state.LatestCheck.CreatedAt
			row.Breaking = output.Breaking[state.LatestCheck.ID]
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
			provider.URL = participantURL(provider.Name)
		}
		page.Calls = append(page.Calls, provider)
	}

	for _, consumer := range output.CalledBy {
		page.CalledBy = append(page.CalledBy, Consumer{Name: consumer, URL: participantURL(consumer)})
	}

	return page
}

func checkURL(checkID int64) string {
	return "/checks/" + strconv.FormatInt(checkID, 10)
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}
