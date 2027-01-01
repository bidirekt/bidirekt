package list_environment_checks

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	environmentIDParam = "id"
	tabParam           = "tab"
	nameParam          = "name"
	pageParam          = "page"

	listEnvironmentChecksTemplate = "list_environment_checks.html"
)

var tabLabels = map[Tab]string{
	TabAll:     "All",
	TabBlocked: "Blocked",
}

type ListEnvironmentChecksPage struct {
	Header         *model.EnvironmentHeader
	Blocked        int
	BlockedURL     string
	EnvironmentURL string
	Tab            Tab
	Tabs           []pages.TabLink
	Name           string
	Checks         []CheckRow
	Pager          pages.Pager
}

type CheckRow struct {
	ListedCheck
	Label          string
	BlockedSummary breakreport.Phrase
	ParticipantURL string
	VersionURL     string
}

func newListEnvironmentChecksPage(input ListEnvironmentChecksInput, output ListEnvironmentChecksOutput, pager pages.Pager) ListEnvironmentChecksPage {
	environmentID := strconv.FormatInt(output.Header.Environment.ID, 10)
	page := ListEnvironmentChecksPage{
		Header:         output.Header,
		Blocked:        output.Blocked,
		BlockedURL:     "/compatibility?tab=blocked&environment=" + environmentID,
		EnvironmentURL: "/environments/" + environmentID,
		Tab:            input.Tab,
		Name:           input.Name,
		Pager:          pager,
	}
	for _, tab := range tabs {
		query := url.Values{tabParam: {string(tab)}}
		if input.Name != "" {
			query.Set(nameParam, input.Name)
		}
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   tabLabels[tab],
			URL:     page.EnvironmentURL + "/checks?" + query.Encode(),
			Current: tab == input.Tab,
		})
	}
	for _, listed := range output.Checks {
		page.Checks = append(page.Checks, CheckRow{
			ListedCheck:    listed,
			Label:          breakreport.ToCheckLabel(listed.Check.Deployable),
			BlockedSummary: breakreport.ToBlockedSummary(listed.Breaking),
			ParticipantURL: pages.HistoryParticipantURL(listed.Check.Participant),
			VersionURL:     pages.HistoryVersionURL(listed.Check.Participant, listed.Check.Version, listed.Check.PublicationID),
		})
	}

	return page
}

const (
	EnvironmentChecksListedMessage = "environment checks listed"
	InvalidIDMessage               = "invalid id"
	InvalidTabMessage              = "invalid tab"
	InvalidPageMessage             = "invalid page"
	EnvironmentNotFoundMessage     = "environment not found"
	PageNotFoundMessage            = "page not found"
)

type ListEnvironmentChecksResponseBody struct {
	Message     string          `json:"message"`
	Environment EnvironmentBody `json:"environment"`
	Blocked     int             `json:"blocked"`
	Tab         Tab             `json:"tab"`
	Name        string          `json:"name"`
	Checks      []CheckBody     `json:"checks"`
	Page        int64           `json:"page"`
	PageCount   int64           `json:"pageCount"`
	Total       int             `json:"total"`
}

type EnvironmentBody struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Running        int       `json:"running"`
	LastDeployedAt null.Time `json:"lastDeployedAt"`
	Deployments    int       `json:"deployments"`
	Checks         int       `json:"checks"`
}

type CheckBody struct {
	ID                 int64                    `json:"id"`
	Participant        string                   `json:"participant"`
	CurrentParticipant null.String              `json:"currentParticipant"`
	Version            string                   `json:"version"`
	PublicationID      null.Int                 `json:"publicationId"`
	Deployable         bool                     `json:"deployable"`
	Label              string                   `json:"label"`
	CreatedAt          time.Time                `json:"createdAt"`
	Breaking           breakreport.BreakingBody `json:"breaking"`
}

func toListEnvironmentChecksResponseBody(input ListEnvironmentChecksInput, pageCount int64, output ListEnvironmentChecksOutput) ListEnvironmentChecksResponseBody {
	body := ListEnvironmentChecksResponseBody{
		Message:     EnvironmentChecksListedMessage,
		Environment: toEnvironmentBody(output.Header),
		Blocked:     output.Blocked,
		Tab:         input.Tab,
		Name:        input.Name,
		Checks:      make([]CheckBody, 0, len(output.Checks)),
		Page:        input.Page,
		PageCount:   pageCount,
		Total:       output.Total,
	}
	for _, listed := range output.Checks {
		body.Checks = append(body.Checks, CheckBody{
			ID:                 listed.Check.ID,
			Participant:        listed.Check.Participant.Name,
			CurrentParticipant: listed.Check.Participant.CurrentName,
			Version:            listed.Check.Version,
			PublicationID:      listed.Check.PublicationID,
			Deployable:         listed.Check.Deployable,
			Label:              breakreport.ToCheckLabel(listed.Check.Deployable),
			CreatedAt:          listed.Check.CreatedAt,
			Breaking:           breakreport.ToBreakingBody(listed.Breaking),
		})
	}

	return body
}

func toEnvironmentBody(header *model.EnvironmentHeader) EnvironmentBody {
	return EnvironmentBody{
		ID:             header.Environment.ID,
		Name:           header.Environment.Name,
		Running:        header.Running,
		LastDeployedAt: header.LastDeployedAt,
		Deployments:    header.Deployments,
		Checks:         header.Checks,
	}
}
