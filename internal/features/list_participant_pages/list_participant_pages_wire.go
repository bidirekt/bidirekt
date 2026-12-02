package list_participant_pages

import (
	"net/url"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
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
	Tabs          []TabLink
	Name          string
	NoParticipant bool
	NothingListed string
	Participants  []ParticipantRow
	Pager         pages.Pager
}

type TabLink struct {
	Label   string
	URL     string
	Count   int
	Current bool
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
		page.Tabs = append(page.Tabs, TabLink{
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
