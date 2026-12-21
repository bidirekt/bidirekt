package bearer

import (
	"errors"
	"log"

	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const (
	unauthenticatedMessage = "unauthenticated"
	unavailableMessage     = "service unavailable"
)

// An empty tenant is single-tenant mode, whose one database needs no binding.
func BindTenant(ctx fiber.Ctx, databases repository.Databases, tenantID string) (bound bool, err error) {
	if tenantID == "" {
		return true, nil
	}

	requestCtx := tenant.With(ctx.Context(), tenantID)
	pool, err := databases.Pool(requestCtx)
	if errors.Is(err, tenant.ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	ctx.SetContext(tenant.WithPool(requestCtx, pool))

	return true, nil
}

func RespondUnauthenticated(ctx fiber.Ctx) error {
	ctx.Set(fiber.HeaderWWWAuthenticate, "Bearer")

	return respond.Problem(ctx, fiber.StatusUnauthorized, unauthenticatedMessage)
}

func RespondUnavailable(ctx fiber.Ctx, err error) error {
	log.Printf("request %s %s failed: %v", ctx.Method(), ctx.Path(), err)

	return respond.Problem(ctx, fiber.StatusServiceUnavailable, unavailableMessage)
}
