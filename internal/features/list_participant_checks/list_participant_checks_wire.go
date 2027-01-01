package list_participant_checks

import (
	"net/url"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	nameParam = "name"
	tabParam  = "tab"
	pageParam = "page"

	listParticipantChecksTemplate = "list_participant_checks.html"
)

var tabLabels = map[Tab]string{
	TabAll:     "All",
	TabBlocked: "Blocked",
}

type ListParticipantChecksPage struct {
	Header         *model.ParticipantHeader
	ParticipantURL string
	ParticipantTab string
	Tab            Tab
	Tabs           []pages.TabLink
	Checks         []CheckRow
	Pager          pages.Pager
}

type CheckRow struct {
	ListedCheck
	Label          string
	BlockedSummary breakreport.Phrase
	VersionURL     string
	EnvironmentURL string
}

func newListParticipantChecksPage(tab Tab, output ListParticipantChecksOutput, pager pages.Pager) ListParticipantChecksPage {
	participantName := output.Header.Participant.Name
	page := ListParticipantChecksPage{
		Header:         output.Header,
		ParticipantURL: pages.ParticipantURL(participantName),
		ParticipantTab: "checks",
		Tab:            tab,
		Pager:          pager,
	}
	for _, each := range tabs {
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   tabLabels[each],
			URL:     pages.ParticipantURL(participantName) + "/checks?" + url.Values{tabParam: {string(each)}}.Encode(),
			Current: each == tab,
		})
	}
	for _, listed := range output.Checks {
		page.Checks = append(page.Checks, CheckRow{
			ListedCheck:    listed,
			Label:          breakreport.ToCheckLabel(listed.Check.Deployable),
			BlockedSummary: breakreport.ToBlockedSummary(listed.Breaking),
			VersionURL:     pages.HistoryVersionURL(listed.Check.Participant, listed.Check.Version, listed.Check.PublicationID),
			EnvironmentURL: pages.HistoryEnvironmentURL(listed.Check.Environment),
		})
	}

	return page
}

const (
	ParticipantChecksListedMessage = "participant checks listed"
	InvalidNameMessage             = "invalid name"
	InvalidTabMessage              = "invalid tab"
	InvalidPageMessage             = "invalid page"
	ParticipantNotFoundMessage     = "participant not found"
	PageNotFoundMessage            = "page not found"
)

type ListParticipantChecksResponseBody struct {
	Message     string          `json:"message"`
	Tab         Tab             `json:"tab"`
	Participant ParticipantBody `json:"participant"`
	Checks      []CheckBody     `json:"checks"`
	Page        int64           `json:"page"`
	PageCount   int64           `json:"pageCount"`
	Total       int             `json:"total"`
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

type CheckBody struct {
	ID            int64           `json:"id"`
	Version       string          `json:"version"`
	PublicationID null.Int        `json:"publicationId"`
	Environment   EnvironmentBody `json:"environment"`
	Deployable    bool            `json:"deployable"`
	CreatedAt     time.Time       `json:"createdAt"`
	Breaking      BreakingBody    `json:"breaking"`
}

type EnvironmentBody struct {
	ID   null.Int `json:"id"`
	Name string   `json:"name"`
}

type BreakingBody struct {
	Breaks        []string `json:"breaks"`
	NeedsDeployed []string `json:"needsDeployed"`
}

func toListParticipantChecksResponseBody(tab Tab, page, pageCount int64, output ListParticipantChecksOutput) ListParticipantChecksResponseBody {
	header := output.Header
	body := ListParticipantChecksResponseBody{
		Message: ParticipantChecksListedMessage,
		Tab:     tab,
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
		Checks:    make([]CheckBody, 0, len(output.Checks)),
		Page:      page,
		PageCount: pageCount,
		Total:     output.Total,
	}
	for _, listed := range output.Checks {
		body.Checks = append(body.Checks, CheckBody{
			ID:            listed.Check.ID,
			Version:       listed.Check.Version,
			PublicationID: listed.Check.PublicationID,
			Environment:   EnvironmentBody{ID: listed.Check.Environment.ID, Name: listed.Check.Environment.Name},
			Deployable:    listed.Check.Deployable,
			CreatedAt:     listed.Check.CreatedAt,
			Breaking: BreakingBody{
				Breaks:        append([]string{}, listed.Breaking.Breaks...),
				NeedsDeployed: append([]string{}, listed.Breaking.NeedsDeployed...),
			},
		})
	}

	return body
}
