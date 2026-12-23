package tenant

import (
	"context"
	"errors"

	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnknown = errors.New("the tenant has no database")

type idKey struct{}

type poolKey struct{}

func IsID(value string) bool {
	return validations.UUID(value) == nil
}

func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, idKey{}, id)
}

func From(ctx context.Context) string {
	id, _ := ctx.Value(idKey{}).(string)
	return id
}

func WithPool(ctx context.Context, pool *pgxpool.Pool) context.Context {
	return context.WithValue(ctx, poolKey{}, pool)
}

func PoolFrom(ctx context.Context) (*pgxpool.Pool, bool) {
	pool, found := ctx.Value(poolKey{}).(*pgxpool.Pool)
	return pool, found
}
