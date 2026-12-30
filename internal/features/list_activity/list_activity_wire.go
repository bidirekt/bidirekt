package list_activity

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

const (
	typeParam        = "type"
	environmentParam = "environment"
	nameParam        = "name"
	pageParam        = "page"

	activityPath         = "/activity"
	listActivityTemplate = "list_activity.html"

	day            = 24 * time.Hour
	dayGroupLayout = "Jan 2, 2006"
)

var typeLabels = map[Type]string{
	TypeAll:         "Everything",
	TypeDeployments: "Deployments",
	TypeChecks:      "Checks",
	TypeBlocked:     "Blocked only",
}

var typeNouns = map[Type]string{
	TypeAll:         "activity",
	TypeDeployments: "deployment",
	TypeChecks:      "check",
	TypeBlocked:     "blocked check",
}

type ListActivityPage struct {
	Types        []pages.TabLink
	Environments []pages.TabLink
	Type         Type
	Noun         string
	Environment  *model.Environment
	Name         string
	Filtered     bool
	Days         []DayGroup
	Pager        pages.Pager
}

type DayGroup struct {
	Label  string
	Events []EventRow
}

type EventRow struct {
	ListedEvent
	Check          bool
	ParticipantURL string
	VersionURL     string
	EnvironmentURL string
}

func newListActivityPage(input ListActivityInput, output ListActivityOutput, pager pages.Pager, now time.Time) ListActivityPage {
	page := ListActivityPage{
		Type:        input.Type,
		Noun:        typeNouns[input.Type],
		Environment: output.Environment,
		Name:        input.Name,
		Filtered:    input.Type != TypeAll || output.Environment != nil || input.Name != "",
		Pager:       pager,
	}
	for _, activityType := range types {
		page.Types = append(page.Types, pages.TabLink{
			Label:   typeLabels[activityType],
			URL:     activityURL(activityType, output.Environment, input.Name),
			Current: activityType == input.Type,
		})
	}
	page.Environments = append(page.Environments, pages.TabLink{
		Label:   "All environments",
		URL:     activityURL(input.Type, nil, input.Name),
		Current: output.Environment == nil,
	})
	for _, environment := range output.Environments {
		page.Environments = append(page.Environments, pages.TabLink{
			Label:   environment.Name,
			URL:     activityURL(input.Type, &environment, input.Name),
			Current: output.Environment != nil && output.Environment.ID == environment.ID,
		})
	}

	today := now.UTC().Truncate(day)
	for _, listed := range output.Events {
		label := dayLabel(listed.Event.At.UTC().Truncate(day), today)
		if last := len(page.Days) - 1; last < 0 || page.Days[last].Label != label {
			page.Days = append(page.Days, DayGroup{Label: label})
		}
		last := &page.Days[len(page.Days)-1]
		last.Events = append(last.Events, EventRow{
			ListedEvent:    listed,
			Check:          listed.Event.Kind == model.ActivityCheck,
			ParticipantURL: pages.HistoryParticipantURL(listed.Event.Participant),
			VersionURL:     pages.HistoryVersionURL(listed.Event.Participant, listed.Event.Version, listed.Event.PublicationID),
			EnvironmentURL: pages.HistoryEnvironmentURL(listed.Event.Environment),
		})
	}

	return page
}

func dayLabel(at, today time.Time) string {
	switch {
	case at.Equal(today):
		return "Today"
	case at.Equal(today.Add(-day)):
		return "Yesterday"
	}

	return at.Format(dayGroupLayout)
}

func activityURL(activityType Type, environment *model.Environment, name string) string {
	query := url.Values{typeParam: {string(activityType)}}
	if environment != nil {
		query.Set(environmentParam, strconv.FormatInt(environment.ID, 10))
	}
	if name != "" {
		query.Set(nameParam, name)
	}

	return activityPath + "?" + query.Encode()
}

const (
	ActivityListedMessage      = "activity listed"
	InvalidTypeMessage         = "invalid type"
	InvalidEnvironmentMessage  = "invalid environment"
	InvalidPageMessage         = "invalid page"
	EnvironmentNotFoundMessage = "environment not found"
	PageNotFoundMessage        = "page not found"
)

type ListActivityResponseBody struct {
	Message      string            `json:"message"`
	Type         Type              `json:"type"`
	Environments []EnvironmentBody `json:"environments"`
	Environment  *EnvironmentBody  `json:"environment"`
	Events       []EventBody       `json:"events"`
	Page         int64             `json:"page"`
	PageCount    int64             `json:"pageCount"`
	Total        int               `json:"total"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type HistoryEnvironmentBody struct {
	ID   null.Int `json:"id"`
	Name string   `json:"name"`
}

type EventBody struct {
	Kind               model.ActivityKind     `json:"kind"`
	ID                 int64                  `json:"id"`
	At                 time.Time              `json:"at"`
	Participant        string                 `json:"participant"`
	CurrentParticipant null.String            `json:"currentParticipant"`
	Version            string                 `json:"version"`
	PublicationID      null.Int               `json:"publicationId"`
	Environment        HistoryEnvironmentBody `json:"environment"`
	Deployable         bool                   `json:"deployable"`
	RolledBack         bool                   `json:"rolledBack"`
	Breaking           BreakingBody           `json:"breaking"`
}

type BreakingBody struct {
	Breaks        []string `json:"breaks"`
	NeedsDeployed []string `json:"needsDeployed"`
}

func toListActivityResponseBody(activityType Type, page, pageCount int64, output ListActivityOutput) ListActivityResponseBody {
	body := ListActivityResponseBody{
		Message:      ActivityListedMessage,
		Type:         activityType,
		Environments: make([]EnvironmentBody, 0, len(output.Environments)),
		Events:       make([]EventBody, 0, len(output.Events)),
		Page:         page,
		PageCount:    pageCount,
		Total:        output.Total,
	}
	for _, environment := range output.Environments {
		body.Environments = append(body.Environments, toEnvironmentBody(environment))
	}
	if output.Environment != nil {
		environment := toEnvironmentBody(*output.Environment)
		body.Environment = &environment
	}
	for _, listed := range output.Events {
		body.Events = append(body.Events, EventBody{
			Kind:               listed.Event.Kind,
			ID:                 listed.Event.ID,
			At:                 listed.Event.At,
			Participant:        listed.Event.Participant.Name,
			CurrentParticipant: listed.Event.Participant.CurrentName,
			Version:            listed.Event.Version,
			PublicationID:      listed.Event.PublicationID,
			Environment:        HistoryEnvironmentBody{ID: listed.Event.Environment.ID, Name: listed.Event.Environment.Name},
			Deployable:         listed.Event.Deployable,
			RolledBack:         listed.Event.RolledBack,
			Breaking: BreakingBody{
				Breaks:        append([]string{}, listed.Breaking.Breaks...),
				NeedsDeployed: append([]string{}, listed.Breaking.NeedsDeployed...),
			},
		})
	}

	return body
}

func toEnvironmentBody(environment model.Environment) EnvironmentBody {
	return EnvironmentBody{ID: environment.ID, Name: environment.Name}
}
