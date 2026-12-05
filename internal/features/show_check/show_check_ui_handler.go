package show_check

import (
	"embed"
	"io/fs"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_check.html
var pageFiles embed.FS

type ShowCheckUiHandler struct {
	useCase      *ShowCheckUseCase
	sectionFiles []fs.FS
}

func NewShowCheckUiHandler(useCase *ShowCheckUseCase, sectionFiles []fs.FS) *ShowCheckUiHandler {
	return &ShowCheckUiHandler{useCase: useCase, sectionFiles: sectionFiles}
}

func (this *ShowCheckUiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.NoAccessMessage)
	}

	checkID, ok := pages.ParsePositiveInteger(ctx.Params(checkIDParam))
	if !ok {
		return respond.NotFound(ctx)
	}

	output := this.useCase.Execute(ctx.Context(), ShowCheckInput{CheckID: checkID})
	if output.Status == CheckNotFound {
		return respond.Missing(ctx, "No check with ID "+strconv.FormatInt(checkID, 10), pages.BackLink{URL: "/activity?type=checks", Label: "See all checks"})
	}

	return pages.Render(ctx, fiber.StatusOK, pageFiles, showCheckTemplate, newShowCheckPage(output), this.sectionFiles...)
}
