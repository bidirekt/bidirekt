package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var readOnlySnapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

func inTransaction(ctx context.Context, databases Databases, options pgx.TxOptions, run func(tx pgx.Tx) (commit bool)) {
	tx, err := poolOf(ctx, databases).BeginTx(ctx, options)
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if !run(tx) {
		return
	}

	if err := tx.Commit(ctx); err != nil {
		panic(fmt.Errorf("error committing transaction: %w", err))
	}
}
