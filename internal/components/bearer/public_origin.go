package bearer

import (
	"mime"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

const invalidInputMessage = "invalid input"

func (this *Keeper) requireJSONFromPublicOrigin(ctx fiber.Ctx) error {
	if origin := ctx.Get(fiber.HeaderOrigin); origin != "" && origin != this.settings.PublicURL {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	if mediaType, _, err := mime.ParseMediaType(ctx.Get(fiber.HeaderContentType)); err != nil || mediaType != fiber.MIMEApplicationJSON {
		return respond.Problem(ctx, fiber.StatusBadRequest, invalidInputMessage)
	}

	return ctx.Next()
}
