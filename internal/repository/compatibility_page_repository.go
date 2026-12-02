package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	listCompatibilityEnvironmentsQuery = `
		SELECT
			id, name
		FROM
			environments
		ORDER BY
			position
	`
)

type CompatibilityPageRepository struct {
	pool *pgxpool.Pool
}

func NewCompatibilityPageRepository(pool *pgxpool.Pool) *CompatibilityPageRepository {
	return &CompatibilityPageRepository{pool: pool}
}

func (this *CompatibilityPageRepository) ListEnvironments(ctx context.Context) []model.Environment {
	rows, err := this.pool.Query(ctx, listCompatibilityEnvironmentsQuery)
	if err != nil {
		panic(fmt.Errorf("error listing compatibility environments: %w", err))
	}

	environments, err := pgx.AppendRows(make([]model.Environment, 0), rows, func(row pgx.CollectableRow) (model.Environment, error) {
		var environment model.Environment
		err := row.Scan(&environment.ID, &environment.Name)
		return environment, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning compatibility environments: %w", err))
	}

	return environments
}
