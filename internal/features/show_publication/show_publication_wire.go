package show_publication

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	publicationIDParam = "id"

	showPublicationTemplate = "show_publication.html"

	PublicationShownMessage    = "publication shown"
	InvalidIDMessage           = "invalid id"
	PublicationNotFoundMessage = "publication not found"
)

type ShowPublicationPage struct {
	Publication    *model.Publication
	Deleted        bool
	ParticipantURL string
	VersionURL     string
	Files          []pages.ShownFile
}

func toShowPublicationPage(publication *model.Publication) ShowPublicationPage {
	page := ShowPublicationPage{
		Publication: publication,
		Deleted:     !publication.Participant.CurrentName.Valid,
		Files:       pages.ToShownFiles(publication.Files),
	}
	if !page.Deleted {
		page.ParticipantURL = pages.ParticipantURL(publication.Participant.CurrentName.String)
		page.VersionURL = pages.VersionURL(publication.Participant.CurrentName.String, publication.Version)
	}

	return page
}

type ShowPublicationResponseBody struct {
	Message            string               `json:"message"`
	ID                 int64                `json:"id"`
	Participant        string               `json:"participant"`
	CurrentParticipant null.String          `json:"currentParticipant"`
	Version            string               `json:"version"`
	PublishedAt        time.Time            `json:"publishedAt"`
	Files              []model.ContractFile `json:"files"`
}

func toShowPublicationResponseBody(publication *model.Publication) ShowPublicationResponseBody {
	return ShowPublicationResponseBody{
		Message:            PublicationShownMessage,
		ID:                 publication.ID,
		Participant:        publication.Participant.Name,
		CurrentParticipant: publication.Participant.CurrentName,
		Version:            publication.Version,
		PublishedAt:        publication.PublishedAt,
		Files:              append([]model.ContractFile{}, publication.Files...),
	}
}
