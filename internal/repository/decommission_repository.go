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
	isDecommissionedQuery = `
		SELECT EXISTS(SELECT 1 FROM participants WHERE id = $1 AND decommissioned)
	`

	isDecommissionedInQuery = `
		SELECT EXISTS(SELECT 1 FROM decommissions WHERE participant_id = $1 AND environment_id = $2)
	`

	ranInQuery = `
		SELECT EXISTS(SELECT 1 FROM deployments WHERE participant_id = $1 AND environment_id = $2)
	`

	holdEnvironmentQuery = `
		SELECT name FROM environments WHERE id = $1 FOR KEY SHARE
	`

	holdEnvironmentOfDecommissionQuery = `
		SELECT 1
		FROM environments e
		JOIN decommissions d ON d.environment_id = e.id
		WHERE d.id = $1 AND d.participant_id = $2
		FOR KEY SHARE OF e
	`

	deleteCurrentDeploymentQuery = `
		DELETE FROM current_deployments WHERE participant_id = $1 AND environment_id = $2
	`

	insertDecommissionQuery = `
		INSERT INTO decommissions
			(participant_id, environment_id, environment_name, decommissioned_at)
		VALUES
			($1, $2, $3, clock_timestamp())
	`

	deleteDecommissionQuery = `
		DELETE FROM decommissions
		WHERE id = $1 AND participant_id = $2
		RETURNING environment_id, environment_name
	`

	updateDecommissionedQuery = `
		UPDATE
			participants
		SET
			decommissioned = EXISTS (
				SELECT 1 FROM decommissions WHERE participant_id = $1
			) AND NOT EXISTS (
				SELECT 1 FROM deployments d
				WHERE d.participant_id = $1
				  AND d.environment_id IS NOT NULL
				  AND NOT EXISTS (
					SELECT 1 FROM decommissions
					WHERE participant_id = $1 AND environment_id = d.environment_id
				  )
			)
		WHERE
			id = $1
	`

	decommissionColumns = `
		SELECT d.id, d.environment_id, d.environment_name, d.decommissioned_at
		FROM decommissions d
	`

	findDecommissionQuery = decommissionColumns + `
		WHERE d.id = $1 AND d.participant_id = $2
	`

	listDecommissionsQuery = decommissionColumns + `
		LEFT JOIN environments e ON e.id = d.environment_id
		WHERE d.participant_id = $1
		ORDER BY e.position NULLS LAST, d.id
	`
)

type DecommissionRepository struct {
	databases Databases
}

func NewDecommissionRepository(databases Databases) *DecommissionRepository {
	return &DecommissionRepository{databases: databases}
}

func (this *DecommissionRepository) IsDecommissionedIn(ctx context.Context, participantID, environmentID int64) bool {
	return isDecommissionedIn(ctx, PoolOf(ctx, this.databases), participantID, environmentID)
}

// RanIn answers whether the participant was ever deployed in the environment.
func (this *DecommissionRepository) RanIn(ctx context.Context, participantID, environmentID int64) bool {
	return ranIn(ctx, PoolOf(ctx, this.databases), participantID, environmentID)
}

func (this *DecommissionRepository) Find(ctx context.Context, participantID, decommissionID int64) (*model.Decommission, bool) {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, findDecommissionQuery, decommissionID, participantID)
	if err != nil {
		panic(fmt.Errorf("error finding decommission: %w", err))
	}

	decommission, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[model.Decommission])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding decommission: %w", err))
	}

	return decommission, true
}

// List has the decommissions of the environments in their order, and then those of deleted environments.
func (this *DecommissionRepository) List(ctx context.Context, participantID int64) []model.Decommission {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listDecommissionsQuery, participantID)
	if err != nil {
		panic(fmt.Errorf("error listing decommissions: %w", err))
	}

	decommissions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[model.Decommission])
	if err != nil {
		panic(fmt.Errorf("error scanning decommissions: %w", err))
	}

	return decommissions
}

func (this *DecommissionRepository) Decommission(ctx context.Context, participant *model.Participant, environmentID int64) (outcome DecommissionOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if _, exists := lockParticipant(ctx, tx, participant.ID, participantForNoKeyUpdate); !exists {
			outcome = DecommissionParticipantNotFound
			return false
		}

		environmentName, exists := holdEnvironment(ctx, tx, environmentID)
		if !exists {
			outcome = DecommissionEnvironmentNotFound
			return false
		}

		if isDecommissionedIn(ctx, tx, participant.ID, environmentID) {
			outcome = DecommissionAlreadyExists
			return false
		}

		stopped, err := tx.Exec(ctx, deleteCurrentDeploymentQuery, participant.ID, environmentID)
		if err != nil {
			panic(fmt.Errorf("error deleting current deployment: %w", err))
		}

		if stopped.RowsAffected() == 0 && !ranIn(ctx, tx, participant.ID, environmentID) {
			outcome = DecommissionNeverRan
			return false
		}

		if _, err := tx.Exec(ctx, insertDecommissionQuery, participant.ID, environmentID, environmentName); err != nil {
			panic(fmt.Errorf("error inserting decommission: %w", err))
		}

		updateDecommissioned(ctx, tx, participant.ID)
		insertRegistryChange(ctx, tx, registryChange{
			Kind:            model.ActivityParticipantDecommissioned,
			ParticipantID:   null.IntFrom(participant.ID),
			ParticipantName: null.StringFrom(participant.Name),
			EnvironmentID:   null.IntFrom(environmentID),
			EnvironmentName: null.StringFrom(environmentName),
		})

		outcome = ParticipantDecommissioned

		return true
	})

	return outcome
}

func (this *DecommissionRepository) Reactivate(ctx context.Context, participant *model.Participant, decommissionID int64) (outcome ReactivationOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if _, exists := lockParticipant(ctx, tx, participant.ID, participantForNoKeyUpdate); !exists {
			outcome = ReactivationParticipantNotFound
			return false
		}

		// A rename holds the environment and then its decommissions, so the environment goes first here too.
		if _, err := tx.Exec(ctx, holdEnvironmentOfDecommissionQuery, decommissionID, participant.ID); err != nil {
			panic(fmt.Errorf("error holding the environment of the decommission: %w", err))
		}

		change := registryChange{
			Kind:            model.ActivityParticipantReactivated,
			ParticipantID:   null.IntFrom(participant.ID),
			ParticipantName: null.StringFrom(participant.Name),
		}

		err := tx.QueryRow(ctx, deleteDecommissionQuery, decommissionID, participant.ID).Scan(&change.EnvironmentID, &change.EnvironmentName)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = ReactivationDecommissionNotFound
			return false
		}
		if err != nil {
			panic(fmt.Errorf("error deleting decommission: %w", err))
		}

		updateDecommissioned(ctx, tx, participant.ID)
		insertRegistryChange(ctx, tx, change)

		outcome = ParticipantReactivated

		return true
	})

	return outcome
}

// updateDecommissioned stores whether the participant is decommissioned everywhere it ran. Being stored, the answer
// outlives the deletion of an environment.
func updateDecommissioned(ctx context.Context, tx pgx.Tx, participantID int64) {
	if _, err := tx.Exec(ctx, updateDecommissionedQuery, participantID); err != nil {
		panic(fmt.Errorf("error updating the decommissioned participant: %w", err))
	}
}

// holdEnvironment keeps the environment from being renamed or deleted until the transaction ends.
func holdEnvironment(ctx context.Context, tx pgx.Tx, environmentID int64) (name string, exists bool) {
	err := tx.QueryRow(ctx, holdEnvironmentQuery, environmentID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}
	if err != nil {
		panic(fmt.Errorf("error holding environment: %w", err))
	}

	return name, true
}

func isDecommissioned(ctx context.Context, q Querier, participantID int64) (decommissioned bool) {
	if err := q.QueryRow(ctx, isDecommissionedQuery, participantID).Scan(&decommissioned); err != nil {
		panic(fmt.Errorf("error checking whether the participant is decommissioned: %w", err))
	}

	return decommissioned
}

func isDecommissionedIn(ctx context.Context, q Querier, participantID, environmentID int64) (decommissioned bool) {
	if err := q.QueryRow(ctx, isDecommissionedInQuery, participantID, environmentID).Scan(&decommissioned); err != nil {
		panic(fmt.Errorf("error checking whether the participant is decommissioned in the environment: %w", err))
	}

	return decommissioned
}

func ranIn(ctx context.Context, q Querier, participantID, environmentID int64) (ran bool) {
	if err := q.QueryRow(ctx, ranInQuery, participantID, environmentID).Scan(&ran); err != nil {
		panic(fmt.Errorf("error checking whether the participant ran in the environment: %w", err))
	}

	return ran
}
