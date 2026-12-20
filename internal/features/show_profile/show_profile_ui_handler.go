package show_profile

import (
	"embed"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

//go:embed show_profile.html
var pageFiles embed.FS

type ShowProfileUiHandler struct {
	useCase *ShowProfileUseCase
}

func NewShowProfileUiHandler(useCase *ShowProfileUseCase) *ShowProfileUiHandler {
	return &ShowProfileUiHandler{useCase: useCase}
}

func (this *ShowProfileUiHandler) Handle(ctx fiber.Ctx) error {
	page, ok := pages.RequestedPage(ctx, pageParam)
	if !ok {
		return respond.NotFound(ctx)
	}

	return this.render(ctx, fiber.StatusOK, page, "", "")
}

func (this *ShowProfileUiHandler) RenderFirstPage(ctx fiber.Ctx, status int, field, message string) error {
	return this.render(ctx, status, firstPage, field, message)
}

func (this *ShowProfileUiHandler) render(ctx fiber.Ctx, status int, page int64, field, message string) error {
	principal, _ := access.PrincipalFrom(ctx)
	output := this.useCase.Execute(ctx.Context(), ShowProfileInput{UserID: principal.UserID, Page: page})
	pager, ok := pages.NewPager(ctx, pageParam, page, output.Total)
	if !ok {
		return respond.NotFound(ctx)
	}

	return pages.Render(ctx, status, pageFiles, showProfileTemplate, ShowProfilePage{
		Email:                 principal.Email,
		Permission:            principal.Permission,
		PermissionDescription: permissionDescriptions[principal.Permission],
		Field:                 field,
		Message:               message,
		APIKeys:               toAPIKeyRows(output.Keys, principal.Permission, time.Now()),
		Pager:                 pager,
	})
}
