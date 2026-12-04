package list_activity

import (
	"context"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/guregu/null"
)

type ListActivityStatus int

const (
	ActivityListed ListActivityStatus = iota
	EnvironmentNotFound
)

type Type string

const (
	TypeAll         Type = "all"
	TypeDeployments Type = "deployments"
	TypeChecks      Type = "checks"
	TypeBlocked     Type = "blocked"
)

var types = []Type{TypeAll, TypeDeployments, TypeChecks, TypeBlocked}

type ListActivityInput struct {
	Type          Type
	EnvironmentID null.Int
	Name          string
	Page          int64
}

type ListActivityOutput struct {
	Status       ListActivityStatus
	Environments []model.Environment
	Environment  *model.Environment
	Events       []ListedEvent
	Total        int
}

type ListedEvent struct {
	Event    model.ActivityEvent
	Breaking model.BlockingCounterparts
}

type ListActivityUseCase struct {
	activityRepository      *repository.ActivityRepository
	environmentRepository   *repository.EnvironmentRepository
	compatibilityRepository *repository.CompatibilityRepository
}

func NewListActivityUseCase(
	activityRepository *repository.ActivityRepository,
	environmentRepository *repository.EnvironmentRepository,
	compatibilityRepository *repository.CompatibilityRepository,
) *ListActivityUseCase {
	return &ListActivityUseCase{
		activityRepository:      activityRepository,
		environmentRepository:   environmentRepository,
		compatibilityRepository: compatibilityRepository,
	}
}

func (this *ListActivityUseCase) Execute(ctx context.Context, input ListActivityInput) ListActivityOutput {
	output := ListActivityOutput{Status: ActivityListed, Environments: this.environmentRepository.List(ctx)}
	if input.EnvironmentID.Valid {
		index := slices.IndexFunc(output.Environments, func(environment model.Environment) bool {
			return environment.ID == input.EnvironmentID.Int64
		})
		if index < 0 {
			return ListActivityOutput{Status: EnvironmentNotFound}
		}
		output.Environment = &output.Environments[index]
	}

	events, total := this.activityRepository.List(
		ctx,
		input.Type == TypeAll || input.Type == TypeDeployments,
		input.Type != TypeDeployments,
		input.Type == TypeBlocked,
		input.EnvironmentID,
		strings.ToLower(input.Name),
		pages.PageSize,
		pages.Offset(input.Page),
	)
	output.Events = this.toListedEvents(ctx, events)
	output.Total = total

	return output
}

func (this *ListActivityUseCase) toListedEvents(ctx context.Context, events []model.ActivityEvent) []ListedEvent {
	var blockedIDs []int64
	for _, event := range events {
		if event.Kind == model.ActivityCheck && !event.Deployable {
			blockedIDs = append(blockedIDs, event.ID)
		}
	}

	breaking := this.compatibilityRepository.ListBreakingCounterparts(ctx, blockedIDs)

	listed := make([]ListedEvent, 0, len(events))
	for _, event := range events {
		listedEvent := ListedEvent{Event: event}
		if event.Kind == model.ActivityCheck {
			listedEvent.Breaking = breaking[event.ID]
		}
		listed = append(listed, listedEvent)
	}

	return listed
}
