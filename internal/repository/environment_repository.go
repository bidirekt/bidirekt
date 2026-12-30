package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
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
		LOCK TABLE environments IN SHARE ROW EXCLUSIVE MODE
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

	lockEnvironmentQuery = `
		SELECT name FROM environments WHERE id = $1 FOR UPDATE
	`

	environmentRunsAnythingQuery = `
		SELECT EXISTS(SELECT 1 FROM current_deployments WHERE environment_id = $1)
	`

	renameDecommissionsEnvironmentQuery = `
		UPDATE decommissions SET environment_name = $2 WHERE environment_id = $1
	`

	renameEnvironmentQuery = `
		UPDATE
			environments
		SET
			name = $2
		WHERE
			id = $1
	`

	deleteEnvironmentQuery = `
		DELETE FROM environments WHERE id = $1
	`
)

type EnvironmentRepository struct {
	databases Databases
}

func NewEnvironmentRepository(databases Databases) *EnvironmentRepository {
	return &EnvironmentRepository{databases: databases}
}

func (this *EnvironmentRepository) FindByName(ctx context.Context, name string) (*model.Environment, bool) {
	e := &model.Environment{}
	err := PoolOf(ctx, this.databases).QueryRow(ctx, findEnvironmentByNameQuery, name).Scan(&e.ID, &e.Name)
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
	err := PoolOf(ctx, this.databases).QueryRow(ctx, findEnvironmentByIDQuery, id).Scan(&e.ID, &e.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding environment by id: %w", err))
	}
	return e, true
}

func (this *EnvironmentRepository) Create(ctx context.Context, e *model.Environment, after string) (outcome CreateEnvironmentOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		lockEnvironments(ctx, tx)

		var exists bool
		if err := tx.QueryRow(ctx, environmentNameExistsQuery, e.Name).Scan(&exists); err != nil {
			panic(fmt.Errorf("error checking environment name: %w", err))
		}

		if exists {
			outcome = EnvironmentExists
			return false
		}

		position, found := positionAfter(ctx, tx, after)
		if !found {
			outcome = EnvironmentAfterNotFound
			return false
		}

		if _, err := tx.Exec(ctx, shiftEnvironmentsBehindQuery, position-1); err != nil {
			panic(fmt.Errorf("error shifting environments: %w", err))
		}

		err := tx.QueryRow(ctx, insertEnvironmentQuery, e.Name, position).Scan(&e.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = EnvironmentExists
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting environment: %w", err))
		}

		outcome = EnvironmentCreated

		return true
	})

	return outcome
}

func (this *EnvironmentRepository) MoveUp(ctx context.Context, id int64) (found bool) {
	return this.swapWithNeighbour(ctx, id, findEnvironmentNeighbourAboveQuery)
}

func (this *EnvironmentRepository) MoveDown(ctx context.Context, id int64) (found bool) {
	return this.swapWithNeighbour(ctx, id, findEnvironmentNeighbourBelowQuery)
}

func (this *EnvironmentRepository) swapWithNeighbour(ctx context.Context, id int64, findNeighbourQuery string) (found bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		lockEnvironments(ctx, tx)

		var exists bool
		if err := tx.QueryRow(ctx, environmentIDExistsQuery, id).Scan(&exists); err != nil {
			panic(fmt.Errorf("error finding environment: %w", err))
		}

		if !exists {
			return false
		}

		var neighbourID int64
		err := tx.QueryRow(ctx, findNeighbourQuery, id).Scan(&neighbourID)
		if errors.Is(err, pgx.ErrNoRows) {
			found = true
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error finding neighbouring environment: %w", err))
		}

		if _, err := tx.Exec(ctx, swapEnvironmentPositionsQuery, id, neighbourID); err != nil {
			panic(fmt.Errorf("error swapping environment positions: %w", err))
		}

		found = true

		return true
	})

	return found
}

// lockEnvironments serializes the writes to the order even on an empty table, where no row exists to lock; the statements after it see what the previous holder committed.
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
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listEnvironmentsQuery)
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
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listEnvironmentNamesQuery)
	if err != nil {
		panic(fmt.Errorf("error listing environment names: %w", err))
	}

	names, err := pgx.AppendRows(make([]string, 0), rows, pgx.RowTo[string])
	if err != nil {
		panic(fmt.Errorf("error listing environment names: %w", err))
	}

	return names
}

// Rename holds the environment's row, that every deployment and decommission there holds too, so what runs is read after
// they end. One renamed since it was read is not found.
func (this *EnvironmentRepository) Rename(ctx context.Context, e *model.Environment, newName string) (outcome RenameEnvironmentOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		lockEnvironments(ctx, tx)

		if name, exists := lockEnvironment(ctx, tx, e.ID); !exists || name != e.Name {
			outcome = RenameEnvironmentNotFound
			return false
		}

		if environmentRunsAnything(ctx, tx, e.ID) {
			outcome = RenameEnvironmentInUse
			return false
		}

		_, err := tx.Exec(ctx, renameEnvironmentQuery, e.ID, newName)
		if isUniqueViolation(err) {
			outcome = RenameEnvironmentNameTaken
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error renaming environment: %w", err))
		}

		if _, err := tx.Exec(ctx, renameDecommissionsEnvironmentQuery, e.ID, newName); err != nil {
			panic(fmt.Errorf("error renaming the environment of its decommissions: %w", err))
		}

		insertRegistryChange(ctx, tx, registryChange{
			Kind:            model.ActivityEnvironmentRenamed,
			EnvironmentID:   null.IntFrom(e.ID),
			EnvironmentName: null.StringFrom(e.Name),
			NewName:         null.StringFrom(newName),
		})

		outcome = EnvironmentRenamed

		return true
	})

	return outcome
}

// Delete holds the environment's row as Rename does. Its deployments and checks stay, with its name, and the deletion
// joins them. The positions of the others are left with the gap, that their order does not notice.
func (this *EnvironmentRepository) Delete(ctx context.Context, environmentID int64) (outcome DeleteEnvironmentOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		lockEnvironments(ctx, tx)

		name, exists := lockEnvironment(ctx, tx, environmentID)
		if !exists {
			outcome = DeleteEnvironmentNotFound
			return false
		}

		if environmentRunsAnything(ctx, tx, environmentID) {
			outcome = DeleteEnvironmentInUse
			return false
		}

		insertRegistryChange(ctx, tx, registryChange{Kind: model.ActivityEnvironmentDeleted, EnvironmentName: null.StringFrom(name)})

		if _, err := tx.Exec(ctx, deleteEnvironmentQuery, environmentID); err != nil {
			panic(fmt.Errorf("error deleting environment: %w", err))
		}

		outcome = EnvironmentDeleted

		return true
	})

	return outcome
}

func lockEnvironment(ctx context.Context, tx pgx.Tx, environmentID int64) (name string, exists bool) {
	err := tx.QueryRow(ctx, lockEnvironmentQuery, environmentID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}

	if err != nil {
		panic(fmt.Errorf("error locking environment: %w", err))
	}

	return name, true
}

func environmentRunsAnything(ctx context.Context, tx pgx.Tx, environmentID int64) (runs bool) {
	if err := tx.QueryRow(ctx, environmentRunsAnythingQuery, environmentID).Scan(&runs); err != nil {
		panic(fmt.Errorf("error checking whether anything runs in the environment: %w", err))
	}

	return runs
}
