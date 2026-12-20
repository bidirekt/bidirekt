package show_graph

import (
	"net/url"
	"strconv"

	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
)

const (
	graphNameParam = "name"

	showGraphTemplate = "show_graph.html"
)

type ShowGraphPage struct {
	Name         string
	Environments []EnvironmentSection
}

type EnvironmentSection struct {
	Name    string
	URL     string
	Members []MemberRow
	LeftOut []graphqlcontracts.LeftOut
	Errors  []string
}

type MemberRow struct {
	ParticipantName string
	ParticipantURL  string
	Version         string
	VersionURL      string
}

func newShowGraphPage(output ShowGraphOutput) ShowGraphPage {
	page := ShowGraphPage{Name: output.Name, Environments: make([]EnvironmentSection, 0, len(output.Environments))}
	for _, composed := range output.Environments {
		page.Environments = append(page.Environments, toEnvironmentSection(composed))
	}

	return page
}

func toEnvironmentSection(composed ComposedEnvironment) EnvironmentSection {
	section := EnvironmentSection{
		Name:    composed.Environment.Name,
		URL:     "/environments/" + strconv.FormatInt(composed.Environment.ID, 10),
		Members: make([]MemberRow, 0, len(composed.Members)),
		LeftOut: composed.LeftOut,
		Errors:  composed.Errors,
	}
	for _, member := range composed.Members {
		section.Members = append(section.Members, MemberRow{
			ParticipantName: member.ParticipantName,
			ParticipantURL:  participantURL(member.ParticipantName),
			Version:         member.Version,
			VersionURL:      versionURL(member.ParticipantName, member.Version),
		})
	}

	return section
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
	GraphShownMessage    = "graph shown"
	InvalidNameMessage   = "invalid name"
	GraphNotFoundMessage = "graph not found"
)

type ShowGraphResponseBody struct {
	Message      string                    `json:"message"`
	Name         string                    `json:"name"`
	Environments []ComposedEnvironmentBody `json:"environments"`
}

type ComposedEnvironmentBody struct {
	Environment EnvironmentBody `json:"environment"`
	Members     []MemberBody    `json:"members"`
	LeftOut     []LeftOutBody   `json:"leftOut"`
	Errors      []string        `json:"errors"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type MemberBody struct {
	Participant string `json:"participant"`
	Version     string `json:"version"`
}

type LeftOutBody struct {
	RootField  string `json:"rootField"`
	Coordinate string `json:"coordinate"`
	Cause      string `json:"cause"`
}

func toShowGraphResponseBody(output ShowGraphOutput) ShowGraphResponseBody {
	body := ShowGraphResponseBody{
		Message:      GraphShownMessage,
		Name:         output.Name,
		Environments: make([]ComposedEnvironmentBody, 0, len(output.Environments)),
	}
	for _, composed := range output.Environments {
		environment := ComposedEnvironmentBody{
			Environment: EnvironmentBody{ID: composed.Environment.ID, Name: composed.Environment.Name},
			Members:     make([]MemberBody, 0, len(composed.Members)),
			LeftOut:     make([]LeftOutBody, 0, len(composed.LeftOut)),
			Errors:      append([]string{}, composed.Errors...),
		}
		for _, member := range composed.Members {
			environment.Members = append(environment.Members, MemberBody{Participant: member.ParticipantName, Version: member.Version})
		}
		for _, leftOut := range composed.LeftOut {
			environment.LeftOut = append(environment.LeftOut, LeftOutBody{RootField: leftOut.RootField, Coordinate: leftOut.Coordinate, Cause: leftOut.Cause})
		}
		body.Environments = append(body.Environments, environment)
	}

	return body
}
