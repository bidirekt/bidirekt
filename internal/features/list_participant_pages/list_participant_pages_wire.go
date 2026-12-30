package list_participant_pages

import (
	"net/url"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	tabParam  = "tab"
	nameParam = "name"
	pageParam = "page"

	listParticipantPagesTemplate = "list_participant_pages.html"
)

var tabLabels = map[Tab]string{
	TabAll:            "All",
	TabNeverPublished: "Never published",
}

type ListParticipantPagesPage struct {
	Tab           Tab
	Tabs          []pages.TabLink
	Name          string
	NoParticipant bool
	NothingListed string
	Participants  []ParticipantRow
	Pager         pages.Pager
}

type ParticipantRow struct {
	*model.ParticipantListing
	URL string
}

func newListParticipantPagesPage(input ListParticipantPagesInput, output ListParticipantPagesOutput, pager pages.Pager) ListParticipantPagesPage {
	page := ListParticipantPagesPage{
		Tab:           input.Tab,
		Name:          input.Name,
		NoParticipant: output.Counts[TabAll] == 0 && input.Name == "",
		NothingListed: nothingListedText(input),
		Participants:  make([]ParticipantRow, 0, len(output.Participants)),
		Pager:         pager,
	}

	for _, tab := range tabs {
		page.Tabs = append(page.Tabs, pages.TabLink{
			Label:   tabLabels[tab],
			URL:     participantsURL(tab, input.Name),
			Count:   output.Counts[tab],
			Current: tab == input.Tab,
		})
	}

	for _, participant := range output.Participants {
		page.Participants = append(page.Participants, ParticipantRow{ParticipantListing: participant, URL: participantURL(participant.Name)})
	}

	return page
}

func nothingListedText(input ListParticipantPagesInput) string {
	switch {
	case input.Tab == TabAll:
		return `No participant matches "` + input.Name + `".`
	case input.Name == "":
		return "Every participant has published a contract."
	}

	return `No participant matching "` + input.Name + `" is unpublished.`
}

func participantsURL(tab Tab, name string) string {
	query := url.Values{tabParam: {string(tab)}}
	if name != "" {
		query.Set(nameParam, name)
	}

	return "/participants?" + query.Encode()
}

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

const (
	ParticipantsListedMessage = "participants listed"
	InvalidTabMessage         = "invalid tab"
	InvalidPageMessage        = "invalid page"
	PageNotFoundMessage       = "page not found"
)

type ListParticipantPagesResponseBody struct {
	Message      string            `json:"message"`
	Tab          Tab               `json:"tab"`
	Counts       CountsBody        `json:"counts"`
	Participants []ParticipantBody `json:"participants"`
	Page         int64             `json:"page"`
	PageCount    int64             `json:"pageCount"`
	Total        int               `json:"total"`
}

type CountsBody struct {
	All            int `json:"all"`
	NeverPublished int `json:"neverPublished"`
}

type ParticipantBody struct {
	Name           string      `json:"name"`
	Decommissioned bool        `json:"decommissioned"`
	LatestVersion  null.String `json:"latestVersion"`
	PublishedAt    null.Time   `json:"publishedAt"`
	Calls          int         `json:"calls"`
	CalledBy       int         `json:"calledBy"`
}

func toListParticipantPagesResponseBody(tab Tab, page, pageCount int64, output ListParticipantPagesOutput) ListParticipantPagesResponseBody {
	body := ListParticipantPagesResponseBody{
		Message:      ParticipantsListedMessage,
		Tab:          tab,
		Counts:       CountsBody{All: output.Counts[TabAll], NeverPublished: output.Counts[TabNeverPublished]},
		Participants: make([]ParticipantBody, 0, len(output.Participants)),
		Page:         page,
		PageCount:    pageCount,
		Total:        output.Total,
	}
	for _, participant := range output.Participants {
		body.Participants = append(body.Participants, ParticipantBody{
			Name:           participant.Name,
			Decommissioned: participant.Decommissioned,
			LatestVersion:  participant.LatestVersion,
			PublishedAt:    participant.PublishedAt,
			Calls:          participant.Calls,
			CalledBy:       participant.CalledBy,
		})
	}

	return body
}
