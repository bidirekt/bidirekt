package health

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

const SecretStoreUnavailable = "secret store unavailable"

type SecretStoreReadyHandler struct {
	ready func(ctx context.Context) error
}

func NewSecretStoreReadyHandler(ready func(ctx context.Context) error) *SecretStoreReadyHandler {
	return &SecretStoreReadyHandler{ready: ready}
}

func (this *SecretStoreReadyHandler) Handle(ctx fiber.Ctx) error {
	readyCtx, cancel := context.WithTimeout(ctx.Context(), pingTimeout)
	defer cancel()

	if err := this.ready(readyCtx); err != nil {
		return respond.Problem(ctx, fiber.StatusServiceUnavailable, SecretStoreUnavailable)
	}

	return ctx.Status(fiber.StatusOK).JSON(ReadyResponseBody{Status: HealthOK})
}
