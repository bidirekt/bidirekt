package list_participant_pages

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed list_participant_pages.html
var pageFiles embed.FS

type ListParticipantPagesUiHandler struct {
	useCase *ListParticipantPagesUseCase
}

func NewListParticipantPagesUiHandler(useCase *ListParticipantPagesUseCase) *ListParticipantPagesUiHandler {
	return &ListParticipantPagesUiHandler{useCase: useCase}
}

func (this *ListParticipantPagesUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	tab, ok := pages.RequestedTab(ctx, tabParam, tabs)
	if !ok {
		return respond.NotFound(ctx)
	}

	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	input := ListParticipantPagesInput{
		Tab:  tab,
		Name: string(ctx.Request().URI().QueryArgs().Peek(nameParam)),
		Page: page,
	}
	output := this.useCase.Execute(ctx.Context(), input)

	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, listParticipantPagesTemplate, newListParticipantPagesPage(input, output, pager))
}
