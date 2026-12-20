package health

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const (
	pingTimeout         = 2 * time.Second
	DatabaseUnavailable = "database unavailable"
)

type ReadyHandler struct {
	databases repository.Databases
}

func NewReadyHandler(databases repository.Databases) *ReadyHandler {
	return &ReadyHandler{databases: databases}
}

func (this *ReadyHandler) Handle(ctx fiber.Ctx) error {
	pingCtx, cancel := context.WithTimeout(ctx.Context(), pingTimeout)
	defer cancel()

	pool, err := this.databases.Pool(pingCtx)
	if err != nil {
		return respond.Problem(ctx, fiber.StatusServiceUnavailable, DatabaseUnavailable)
	}

	if err := pool.Ping(pingCtx); err != nil {
		return respond.Problem(ctx, fiber.StatusServiceUnavailable, DatabaseUnavailable)
	}

	return ctx.Status(fiber.StatusOK).JSON(ReadyResponseBody{Status: HealthOK})
}
