package tenant

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnknown = errors.New("the tenant has no database")

type idKey struct{}

type poolKey struct{}

func IsID(value string) bool {
	if len(value) != 36 {
		return false
	}

	for index, character := range value {
		switch index {
		case 8, 13, 18, 23:
			if character != '-' {
				return false
			}
		default:
			if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
				return false
			}
		}
	}

	return true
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
