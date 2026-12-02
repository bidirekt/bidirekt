package list_environment_checks

import (
	"net/url"
	"strconv"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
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
	Tabs           []TabLink
	Name           string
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
		page.Tabs = append(page.Tabs, TabLink{
			Label:   tabLabels[tab],
			URL:     page.EnvironmentURL + "/checks?" + query.Encode(),
			Current: tab == input.Tab,
		})
	}
	for _, listed := range output.Checks {
		page.Checks = append(page.Checks, CheckRow{
			ListedCheck:    listed,
			ParticipantURL: participantURL(listed.Check.ParticipantName),
			VersionURL:     versionURL(listed.Check.ParticipantName, listed.Check.Version),
		})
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
