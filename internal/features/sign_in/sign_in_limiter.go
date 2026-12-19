package sign_in

import (
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const (
	signInFailureWindow      = 15 * time.Minute
	signInFailuresPerIP      = 50
	signInFailuresPerAccount = 10
	signInEmailLocalsName    = "signInEmail"
)

type SignInLimiter struct {
	perIP      fiber.Handler
	perAccount fiber.Handler
}

func NewSignInLimiter() *SignInLimiter {
	return &SignInLimiter{
		perIP: newSignInFailureLimiter(signInFailuresPerIP, func(ctx fiber.Ctx) string {
			return tenant.From(ctx.Context()) + " " + ctx.IP()
		}),
		perAccount: newSignInFailureLimiter(signInFailuresPerAccount, func(ctx fiber.Ctx) string {
			email, _ := ctx.Locals(signInEmailLocalsName).(string)
			return tenant.From(ctx.Context()) + " " + ctx.IP() + " " + email
		}),
	}
}

func newSignInFailureLimiter(maxFailures int, key func(fiber.Ctx) string) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:                    maxFailures,
		Expiration:             signInFailureWindow,
		LimiterMiddleware:      limiter.SlidingWindow{},
		SkipSuccessfulRequests: true,
		KeyGenerator:           key,
		LimitReached: func(ctx fiber.Ctx) error {
			if respond.PageRequested(ctx) {
				return respondTooManyAttemptsPage(ctx)
			}

			return respond.Problem(ctx, fiber.StatusTooManyRequests, TooManySignInAttemptsMessage)
		},
	})
}

func (this *SignInLimiter) PerIP(ctx fiber.Ctx) error {
	return this.perIP(ctx)
}

func (this *SignInLimiter) PerAccount(emailFrom func(fiber.Ctx) string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		ctx.Locals(signInEmailLocalsName, strings.ToLower(emailFrom(ctx)))
		return this.perAccount(ctx)
	}
}
