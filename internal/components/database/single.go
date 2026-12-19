package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Single struct {
	pool *pgxpool.Pool
}

func NewSingle(pool *pgxpool.Pool) *Single {
	return &Single{pool: pool}
}

func (this *Single) Pool(context.Context) (*pgxpool.Pool, error) {
	return this.pool, nil
}

func (this *Single) Close() {
	this.pool.Close()
}
