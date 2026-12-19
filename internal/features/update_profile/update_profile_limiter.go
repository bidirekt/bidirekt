package update_profile

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const (
	profileFailureWindow   = 15 * time.Minute
	profileFailuresPerUser = 10
)

func NewUpdateProfileLimiter(renderProfile func(ctx fiber.Ctx, status int, field, message string) error) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:                    profileFailuresPerUser,
		Expiration:             profileFailureWindow,
		LimiterMiddleware:      limiter.SlidingWindow{},
		SkipSuccessfulRequests: true,
		KeyGenerator: func(ctx fiber.Ctx) string {
			principal, _ := access.PrincipalFrom(ctx)
			return tenant.From(ctx.Context()) + " " + principal.UserUUID
		},
		LimitReached: func(ctx fiber.Ctx) error {
			if respond.PageRequested(ctx) {
				return renderProfile(ctx, fiber.StatusTooManyRequests, "", TooManyProfileAttemptsMessage)
			}

			return respond.Problem(ctx, fiber.StatusTooManyRequests, TooManyProfileAttemptsMessage)
		},
	})
}
