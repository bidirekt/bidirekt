package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Databases interface {
	Pool(ctx context.Context) (*pgxpool.Pool, error)
}

func poolOf(ctx context.Context, databases Databases) *pgxpool.Pool {
	pool, err := databases.Pool(ctx)
	if err != nil {
		panic(fmt.Errorf("error resolving database: %w", err))
	}

	return pool
}
