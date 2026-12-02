package list_participant_checks

import (
	"net/url"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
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
	Tab            Tab
	Tabs           []TabLink
	Checks         []CheckRow
	Pager          pages.Pager
}

type TabLink struct {
	Label   string
	URL     string
	Current bool
}

type CheckRow struct {
	ListedCheck
	VersionURL string
}

func newListParticipantChecksPage(tab Tab, output ListParticipantChecksOutput, pager pages.Pager) ListParticipantChecksPage {
	participantName := output.Header.Participant.Name
	page := ListParticipantChecksPage{
		Header:         output.Header,
		ParticipantURL: participantURL(participantName),
		Tab:            tab,
		Pager:          pager,
	}
	for _, each := range tabs {
		page.Tabs = append(page.Tabs, TabLink{
			Label:   tabLabels[each],
			URL:     participantURL(participantName) + "/checks?" + url.Values{tabParam: {string(each)}}.Encode(),
			Current: each == tab,
		})
	}
	for _, listed := range output.Checks {
		page.Checks = append(page.Checks, CheckRow{ListedCheck: listed, VersionURL: versionURL(participantName, listed.Check.Version)})
	}

	return page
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
