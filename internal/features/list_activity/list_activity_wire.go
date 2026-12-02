package list_activity

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bidirekt/broker/internal/components/pages"
	"github.com/bidirekt/broker/internal/model"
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
	Types        []FilterLink
	Environments []FilterLink
	Type         Type
	Noun         string
	Environment  *model.Environment
	Name         string
	Filtered     bool
	Days         []DayGroup
	Pager        pages.Pager
}

type FilterLink struct {
	Label   string
	URL     string
	Current bool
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
		page.Types = append(page.Types, FilterLink{
			Label:   typeLabels[activityType],
			URL:     activityURL(activityType, output.Environment, input.Name),
			Current: activityType == input.Type,
		})
	}
	page.Environments = append(page.Environments, FilterLink{
		Label:   "All environments",
		URL:     activityURL(input.Type, nil, input.Name),
		Current: output.Environment == nil,
	})
	for _, environment := range output.Environments {
		page.Environments = append(page.Environments, FilterLink{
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
		participantName := listed.Event.Participant.Name
		last := &page.Days[len(page.Days)-1]
		last.Events = append(last.Events, EventRow{
			ListedEvent:    listed,
			Check:          listed.Event.Kind == model.ActivityCheck,
			ParticipantURL: participantURL(participantName),
			VersionURL:     versionURL(participantName, listed.Event.Version),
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

func participantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

func versionURL(participantName, version string) string {
	if version == "" || version == "." || version == ".." {
		return ""
	}

	return participantURL(participantName) + "/versions/" + url.PathEscape(version)
}
