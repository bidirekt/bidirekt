package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const findEnvironmentHeaderQuery = `
	SELECT
		e.id,
		e.name,
		(SELECT COUNT(*) FROM current_deployments WHERE environment_id = e.id),
		(SELECT MAX(deployed_at) FROM deployments WHERE environment_id = e.id),
		(SELECT COUNT(*) FROM deployments WHERE environment_id = e.id),
		(SELECT COUNT(*) FROM compatibility_checks WHERE environment_id = e.id)
	FROM
		environments e
	WHERE
		e.id = $1
`

type EnvironmentHeaderRepository struct {
	databases Databases
}

func NewEnvironmentHeaderRepository(databases Databases) *EnvironmentHeaderRepository {
	return &EnvironmentHeaderRepository{databases: databases}
}

func (this *EnvironmentHeaderRepository) Find(ctx context.Context, environmentID int64) (*model.EnvironmentHeader, bool) {
	header := &model.EnvironmentHeader{}
	err := poolOf(ctx, this.databases).QueryRow(ctx, findEnvironmentHeaderQuery, environmentID).Scan(
		&header.Environment.ID,
		&header.Environment.Name,
		&header.Running,
		&header.LastDeployedAt,
		&header.Deployments,
		&header.Checks,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding environment header: %w", err))
	}

	return header, true
}
