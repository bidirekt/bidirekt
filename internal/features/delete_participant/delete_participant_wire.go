package delete_participant

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	ParticipantDeletionMessage           = "participant deletion"
	ParticipantDeletedMessage            = "participant deleted"
	DeleteParticipantInvalidInputMessage = "delete participant invalid input"
	InvalidNameMessage                   = "invalid name"
	ParticipantNotFoundMessage           = "participant not found"
	ParticipantInUseMessage              = "participant is in use"

	participantParam     = "participant"
	participantNameParam = "name"

	participantsPath = "/participants"

	deleteParticipantTemplate = "delete_participant.html"
)

type DeleteParticipantPage struct {
	Name           string
	ParticipantURL string
	InUse          bool
	Versions       string
	Deployments    string
	Checks         string
	RunsIn         string
	Dependents     []DependentRow
	BrokenGraphs   []compatibility_checker.BrokenComposition
}

type DependentRow struct {
	Name    string
	URL     string
	Reasons string
}

type DeleteParticipantRequestBody struct {
	Participant string `json:"participant"`
}

type DeleteParticipantResponseBody struct {
	Message string `json:"message"`
}

type ParticipantInUseResponseBody struct {
	Message      string            `json:"message"`
	Dependents   []DependentBody   `json:"dependents"`
	BrokenGraphs []BrokenGraphBody `json:"brokenGraphs"`
}

type ShowParticipantDeletionResponseBody struct {
	Message      string            `json:"message"`
	Participant  string            `json:"participant"`
	Versions     int               `json:"versions"`
	Deployments  int               `json:"deployments"`
	Checks       int               `json:"checks"`
	Environments []string          `json:"environments"`
	Dependents   []DependentBody   `json:"dependents"`
	BrokenGraphs []BrokenGraphBody `json:"brokenGraphs"`
}

type DependentBody struct {
	Participant     string   `json:"participant"`
	Environments    []string `json:"environments"`
	NewestPublished bool     `json:"newestPublished"`
}

type BrokenGraphBody struct {
	Graph       string   `json:"graph"`
	Environment string   `json:"environment"`
	Errors      []string `json:"errors"`
}

func toShowParticipantDeletionResponseBody(output DeleteParticipantOutput) ShowParticipantDeletionResponseBody {
	return ShowParticipantDeletionResponseBody{
		Message:      ParticipantDeletionMessage,
		Participant:  output.Header.Participant.Name,
		Versions:     output.Header.Versions,
		Deployments:  output.Header.Deployments,
		Checks:       output.Header.Checks,
		Environments: append([]string{}, output.Environments...),
		Dependents:   toDependentBodies(output.Dependents),
		BrokenGraphs: toBrokenGraphBodies(output.BrokenGraphs),
	}
}

func toParticipantInUseResponseBody(output DeleteParticipantOutput) ParticipantInUseResponseBody {
	return ParticipantInUseResponseBody{
		Message:      ParticipantInUseMessage,
		Dependents:   toDependentBodies(output.Dependents),
		BrokenGraphs: toBrokenGraphBodies(output.BrokenGraphs),
	}
}

func toDependentBodies(dependents []model.ParticipantDependent) []DependentBody {
	bodies := make([]DependentBody, 0, len(dependents))
	for _, dependent := range dependents {
		bodies = append(bodies, DependentBody{
			Participant:     dependent.Name,
			Environments:    append([]string{}, dependent.Environments...),
			NewestPublished: dependent.NewestPublished,
		})
	}

	return bodies
}

func toBrokenGraphBodies(brokenGraphs []compatibility_checker.BrokenComposition) []BrokenGraphBody {
	bodies := make([]BrokenGraphBody, 0, len(brokenGraphs))
	for _, broken := range brokenGraphs {
		bodies = append(bodies, BrokenGraphBody{Graph: broken.Name, Environment: broken.Environment.Name, Errors: broken.Errors})
	}

	return bodies
}

func toDeleteParticipantPage(output DeleteParticipantOutput) DeleteParticipantPage {
	name := output.Header.Participant.Name

	return DeleteParticipantPage{
		Name:           name,
		ParticipantURL: participantURL(name),
		InUse:          output.Status == ParticipantInUse,
		Versions:       toCounted(output.Header.Versions, "version"),
		Deployments:    toCounted(output.Header.Deployments, "deployment"),
		Checks:         toCounted(output.Header.Checks, "check"),
		RunsIn:         toSentenceList(output.Environments),
		Dependents:     toDependentRows(output.Dependents),
		BrokenGraphs:   output.BrokenGraphs,
	}
}

func toDependentRows(dependents []model.ParticipantDependent) []DependentRow {
	rows := make([]DependentRow, 0, len(dependents))
	for _, dependent := range dependents {
		var reasons []string
		if len(dependent.Environments) > 0 {
			reasons = append(reasons, "running in "+strings.Join(dependent.Environments, ", "))
		}
		if dependent.NewestPublished {
			reasons = append(reasons, "newest published")
		}

		rows = append(rows, DependentRow{Name: dependent.Name, URL: participantURL(dependent.Name), Reasons: strings.Join(reasons, " · ")})
	}

	return rows
}

func toCounted(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(count) + " " + noun + "s"
}

func toSentenceList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}

	last := len(names) - 1

	return strings.Join(names[:last], ", ") + " and " + names[last]
}

func participantURL(name string) string {
	return participantsPath + "/" + url.PathEscape(name)
}
