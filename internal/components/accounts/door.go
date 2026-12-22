package accounts

import (
	"errors"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const bearerPrefix = "Bearer "

type Door struct {
	verifier  *Verifier
	databases repository.Databases
}

func NewDoor(verifier *Verifier, databases repository.Databases) *Door {
	return &Door{verifier: verifier, databases: databases}
}

func (this *Door) Require(purpose Purpose) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		token, found := strings.CutPrefix(ctx.Get(fiber.HeaderAuthorization), bearerPrefix)
		if !found {
			return bearer.RespondUnauthenticated(ctx)
		}

		principal, err := this.verifier.Verify(ctx.Context(), token)
		if errors.Is(err, ErrKeySetUnavailable) {
			return bearer.RespondUnavailable(ctx, err)
		}
		if err != nil {
			return bearer.RespondUnauthenticated(ctx)
		}

		if principal.Purpose != purpose {
			return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
		}

		bound, err := bearer.BindTenant(ctx, this.databases, principal.Tenant)
		if err != nil {
			return bearer.RespondUnavailable(ctx, err)
		}

		if !bound {
			return bearer.RespondUnauthenticated(ctx)
		}

		grantPrincipal(ctx, principal)

		return ctx.Next()
	}
}
