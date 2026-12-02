package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/broker/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	findEnvironmentByIDQuery = `
		SELECT id, name FROM environments WHERE id = $1
	`

	findEnvironmentByNameQuery = `
		SELECT
			id, name
		FROM
			environments
		WHERE
			name = $1
	`

	lockEnvironmentsQuery = `
		SELECT
			id
		FROM
			environments
		ORDER BY
			id
		FOR UPDATE
	`

	environmentNameExistsQuery = `
		SELECT EXISTS(SELECT 1 FROM environments WHERE name = $1)
	`

	environmentIDExistsQuery = `
		SELECT EXISTS(SELECT 1 FROM environments WHERE id = $1)
	`

	findEnvironmentPositionByNameQuery = `
		SELECT position FROM environments WHERE name = $1
	`

	findLastEnvironmentPositionQuery = `
		SELECT COALESCE(MAX(position), 0) FROM environments
	`

	shiftEnvironmentsBehindQuery = `
		UPDATE
			environments
		SET
			position = position + 1
		WHERE
			position > $1
	`

	insertEnvironmentQuery = `
		INSERT INTO environments
			(name, position)
		VALUES
			($1, $2)
		ON CONFLICT (name) DO NOTHING
		RETURNING id
	`

	findEnvironmentNeighbourAboveQuery = `
		SELECT
			neighbour.id
		FROM
			environments target
			JOIN environments neighbour ON neighbour.position < target.position
		WHERE
			target.id = $1
		ORDER BY
			neighbour.position DESC
		LIMIT 1
	`

	findEnvironmentNeighbourBelowQuery = `
		SELECT
			neighbour.id
		FROM
			environments target
			JOIN environments neighbour ON neighbour.position > target.position
		WHERE
			target.id = $1
		ORDER BY
			neighbour.position
		LIMIT 1
	`

	swapEnvironmentPositionsQuery = `
		UPDATE
			environments target
		SET
			position = other.position
		FROM
			environments other
		WHERE
			(target.id, other.id) IN (($1, $2), ($2, $1))
	`

	listEnvironmentsQuery = `
		SELECT
			id, name
		FROM
			environments
		ORDER BY
			position
	`

	listEnvironmentNamesQuery = `
		SELECT
			name
		FROM
			environments
		ORDER BY
			position
	`

	renameEnvironmentByNameQuery = `
		UPDATE
			environments
		SET
			name = $2
		WHERE
			name = $1
		RETURNING id
	`

	renameEnvironmentByIDQuery = `
		UPDATE
			environments
		SET
			name = $2
		WHERE
			id = $1
		RETURNING id
	`
)

type EnvironmentRepository struct {
	pool *pgxpool.Pool
}

func NewEnvironmentRepository(pool *pgxpool.Pool) *EnvironmentRepository {
	return &EnvironmentRepository{pool: pool}
}

func (this *EnvironmentRepository) FindByName(ctx context.Context, name string) (*model.Environment, bool) {
	e := &model.Environment{}
	err := this.pool.QueryRow(ctx, findEnvironmentByNameQuery, name).Scan(&e.ID, &e.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding environment by name: %w", err))
	}
	return e, true
}

func (this *EnvironmentRepository) FindByID(ctx context.Context, id int64) (*model.Environment, bool) {
	e := &model.Environment{}
	err := this.pool.QueryRow(ctx, findEnvironmentByIDQuery, id).Scan(&e.ID, &e.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding environment by id: %w", err))
	}
	return e, true
}

func (this *EnvironmentRepository) Create(ctx context.Context, e *model.Environment, after string) CreateEnvironmentOutcome {
	tx, err := this.pool.Begin(ctx)
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	lockEnvironments(ctx, tx)

	var exists bool
	if err := tx.QueryRow(ctx, environmentNameExistsQuery, e.Name).Scan(&exists); err != nil {
		panic(fmt.Errorf("error checking environment name: %w", err))
	}

	if exists {
		return EnvironmentExists
	}

	position, found := positionAfter(ctx, tx, after)
	if !found {
		return EnvironmentAfterNotFound
	}

	if _, err := tx.Exec(ctx, shiftEnvironmentsBehindQuery, position-1); err != nil {
		panic(fmt.Errorf("error shifting environments: %w", err))
	}

	err = tx.QueryRow(ctx, insertEnvironmentQuery, e.Name, position).Scan(&e.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return EnvironmentExists
	}

	if err != nil {
		panic(fmt.Errorf("error inserting environment: %w", err))
	}

	if err := tx.Commit(ctx); err != nil {
		panic(fmt.Errorf("error committing transaction: %w", err))
	}

	return EnvironmentCreated
}

func (this *EnvironmentRepository) MoveUp(ctx context.Context, id int64) (found bool) {
	return this.swapWithNeighbour(ctx, id, findEnvironmentNeighbourAboveQuery)
}

func (this *EnvironmentRepository) MoveDown(ctx context.Context, id int64) (found bool) {
	return this.swapWithNeighbour(ctx, id, findEnvironmentNeighbourBelowQuery)
}

func (this *EnvironmentRepository) swapWithNeighbour(ctx context.Context, id int64, findNeighbourQuery string) (found bool) {
	tx, err := this.pool.Begin(ctx)
	if err != nil {
		panic(fmt.Errorf("error starting transaction: %w", err))
	}

	defer func() { _ = tx.Rollback(ctx) }()

	lockEnvironments(ctx, tx)

	var exists bool
	if err := tx.QueryRow(ctx, environmentIDExistsQuery, id).Scan(&exists); err != nil {
		panic(fmt.Errorf("error finding environment: %w", err))
	}

	if !exists {
		return false
	}

	var neighbourID int64
	err = tx.QueryRow(ctx, findNeighbourQuery, id).Scan(&neighbourID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}

	if err != nil {
		panic(fmt.Errorf("error finding neighbouring environment: %w", err))
	}

	if _, err := tx.Exec(ctx, swapEnvironmentPositionsQuery, id, neighbourID); err != nil {
		panic(fmt.Errorf("error swapping environment positions: %w", err))
	}

	if err := tx.Commit(ctx); err != nil {
		panic(fmt.Errorf("error committing transaction: %w", err))
	}

	return true
}

// lockEnvironments serializes the writes to the order, locking in id order because id never changes; the statements after it see what the previous holder committed.
func lockEnvironments(ctx context.Context, tx pgx.Tx) {
	if _, err := tx.Exec(ctx, lockEnvironmentsQuery); err != nil {
		panic(fmt.Errorf("error locking environments: %w", err))
	}
}

func positionAfter(ctx context.Context, tx pgx.Tx, after string) (position int, found bool) {
	if after == "" {
		var last int
		if err := tx.QueryRow(ctx, findLastEnvironmentPositionQuery).Scan(&last); err != nil {
			panic(fmt.Errorf("error finding last environment position: %w", err))
		}

		return last + 1, true
	}

	var afterPosition int
	err := tx.QueryRow(ctx, findEnvironmentPositionByNameQuery, after).Scan(&afterPosition)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false
	}

	if err != nil {
		panic(fmt.Errorf("error finding environment position: %w", err))
	}

	return afterPosition + 1, true
}

func (this *EnvironmentRepository) List(ctx context.Context) []model.Environment {
	rows, err := this.pool.Query(ctx, listEnvironmentsQuery)
	if err != nil {
		panic(fmt.Errorf("error listing environments: %w", err))
	}

	environments, err := pgx.AppendRows(make([]model.Environment, 0), rows, pgx.RowToStructByPos[model.Environment])
	if err != nil {
		panic(fmt.Errorf("error listing environments: %w", err))
	}

	return environments
}

func (this *EnvironmentRepository) ListNames(ctx context.Context) []string {
	rows, err := this.pool.Query(ctx, listEnvironmentNamesQuery)
	if err != nil {
		panic(fmt.Errorf("error listing environment names: %w", err))
	}

	names, err := pgx.AppendRows(make([]string, 0), rows, pgx.RowTo[string])
	if err != nil {
		panic(fmt.Errorf("error listing environment names: %w", err))
	}

	return names
}

func (this *EnvironmentRepository) RenameByName(ctx context.Context, oldName, newName string) (found, conflict bool) {
	return this.rename(ctx, renameEnvironmentByNameQuery, oldName, newName)
}

func (this *EnvironmentRepository) RenameByID(ctx context.Context, id int64, newName string) (found, conflict bool) {
	return this.rename(ctx, renameEnvironmentByIDQuery, id, newName)
}

func (this *EnvironmentRepository) rename(ctx context.Context, query string, key any, newName string) (found, conflict bool) {
	var id int64
	err := this.pool.QueryRow(ctx, query, key, newName).Scan(&id)
	if isUniqueViolation(err) {
		return true, true
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return false, false
	}

	if err != nil {
		panic(fmt.Errorf("error renaming environment: %w", err))
	}

	return true, false
}
