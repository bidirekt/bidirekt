package show_participant_versions

import (
	"net/url"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	participantNameParam = "name"
	pageParam            = "page"

	showParticipantVersionsTemplate = "show_participant_versions.html"
)

type ShowParticipantVersionsPage struct {
	Header         *model.ParticipantHeader
	ParticipantURL string
	ParticipantTab string
	Versions       []VersionRow
	Pager          pages.Pager
}

type VersionRow struct {
	model.PublishedVersion
	URL    string
	Newest bool
}

func newShowParticipantVersionsPage(output ShowParticipantVersionsOutput, pager pages.Pager) ShowParticipantVersionsPage {
	header, versions := output.Header, output.Versions
	page := ShowParticipantVersionsPage{
		Header:         header,
		ParticipantURL: participantURL(header.Participant.Name),
		ParticipantTab: "versions",
		Versions:       make([]VersionRow, len(versions)),
		Pager:          pager,
	}
	for i, version := range versions {
		page.Versions[i] = VersionRow{
			PublishedVersion: version,
			URL:              versionURL(header.Participant.Name, version.Version),
			Newest:           version.Version == header.LatestVersion.String,
		}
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
