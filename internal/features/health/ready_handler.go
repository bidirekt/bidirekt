package health

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pingTimeout         = 2 * time.Second
	DatabaseUnavailable = "database unavailable"
)

type ReadyHandler struct {
	pool *pgxpool.Pool
}

func NewReadyHandler(pool *pgxpool.Pool) *ReadyHandler {
	return &ReadyHandler{pool: pool}
}

func (this *ReadyHandler) Handle(ctx fiber.Ctx) error {
	pingCtx, cancel := context.WithTimeout(ctx.Context(), pingTimeout)
	defer cancel()

	if err := this.pool.Ping(pingCtx); err != nil {
		return respond.Problem(ctx, fiber.StatusServiceUnavailable, DatabaseUnavailable)
	}

	return ctx.Status(fiber.StatusOK).JSON(ReadyResponseBody{Status: HealthOK})
}
