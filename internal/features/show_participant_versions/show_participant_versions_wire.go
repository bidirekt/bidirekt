package show_participant_versions

import (
	"net/url"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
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

const (
	ParticipantVersionsListedMessage = "participant versions listed"
	InvalidNameMessage               = "invalid name"
	InvalidPageMessage               = "invalid page"
	ParticipantNotFoundMessage       = "participant not found"
	PageNotFoundMessage              = "page not found"
)

type ShowParticipantVersionsResponseBody struct {
	Message     string          `json:"message"`
	Participant ParticipantBody `json:"participant"`
	Versions    []VersionBody   `json:"versions"`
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

type VersionBody struct {
	Version     string            `json:"version"`
	PublishedAt time.Time         `json:"publishedAt"`
	DeployedIn  []EnvironmentBody `json:"deployedIn"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toShowParticipantVersionsResponseBody(page, pageCount int64, output ShowParticipantVersionsOutput) ShowParticipantVersionsResponseBody {
	header := output.Header
	body := ShowParticipantVersionsResponseBody{
		Message: ParticipantVersionsListedMessage,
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
		Versions:  make([]VersionBody, 0, len(output.Versions)),
		Page:      page,
		PageCount: pageCount,
		Total:     output.Total,
	}
	for _, version := range output.Versions {
		versionBody := VersionBody{Version: version.Version, PublishedAt: version.PublishedAt, DeployedIn: make([]EnvironmentBody, 0, len(version.DeployedIn))}
		for _, environment := range version.DeployedIn {
			versionBody.DeployedIn = append(versionBody.DeployedIn, EnvironmentBody{ID: environment.ID, Name: environment.Name})
		}
		body.Versions = append(body.Versions, versionBody)
	}

	return body
}
