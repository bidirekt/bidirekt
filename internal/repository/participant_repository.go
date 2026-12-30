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
	findParticipantByNameQuery = `
		SELECT
			id, name, decommissioned
		FROM
			participants
		WHERE
			name = $1
	`

	insertParticipantQuery = `
		INSERT INTO participants
			(name)
		VALUES
			($1)
		ON CONFLICT (name) DO NOTHING
		RETURNING id
	`

	hasPublishedQuery = `
		SELECT EXISTS(SELECT 1 FROM contract_versions WHERE participant_id = $1)
	`

	renameParticipantQuery = `
		UPDATE participants SET name = $2 WHERE id = $1
	`

	runsAnywhereQuery = `
		SELECT EXISTS(SELECT 1 FROM current_deployments WHERE participant_id = $1)
	`

	deleteParticipantQuery = `
		DELETE FROM participants WHERE id = $1 RETURNING name
	`

	hasContractForVersionQuery = `
		SELECT EXISTS(SELECT 1 FROM contract_versions WHERE participant_id = $1 AND version = $2)
	`

	listParticipantNamesQuery = `
		SELECT
			name
		FROM
			participants
		ORDER BY
			name COLLATE "C"
	`
)

type ParticipantRepository struct {
	databases Databases
}

func NewParticipantRepository(databases Databases) *ParticipantRepository {
	return &ParticipantRepository{databases: databases}
}

func (this *ParticipantRepository) FindByName(ctx context.Context, name string) (*model.Participant, bool) {
	p := &model.Participant{}
	err := PoolOf(ctx, this.databases).QueryRow(ctx, findParticipantByNameQuery, name).Scan(&p.ID, &p.Name, &p.Decommissioned)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding participant by name: %w", err))
	}
	return p, true
}

// Create holds the name's lock while it asks each reserving protocol, so a name is never taken by a participant
// and reserved at once.
func (this *ParticipantRepository) Create(ctx context.Context, p *model.Participant, reserved []ReservedNames) (result CreateParticipantResult) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		LockParticipantName(ctx, tx, p.Name)

		if message, isReserved := reservedNameMessage(ctx, tx, p.Name, reserved); isReserved {
			result = CreateParticipantResult{Outcome: ParticipantNameReserved, Message: message}
			return false
		}

		err := tx.QueryRow(ctx, insertParticipantQuery, p.Name).Scan(&p.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			result = CreateParticipantResult{Outcome: ParticipantExists}
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting participant: %w", err))
		}

		result = CreateParticipantResult{Outcome: ParticipantCreated}

		return true
	})

	return result
}

// Rename holds the new name's lock, as Create does, and the participant's, so a publication is never under the old name.
func (this *ParticipantRepository) Rename(ctx context.Context, p *model.Participant, newName string, reserved []ReservedNames) (result RenameParticipantResult) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		LockParticipantName(ctx, tx, newName)

		if name, exists := lockParticipant(ctx, tx, p.ID, participantForUpdate); !exists || name != p.Name {
			result = RenameParticipantResult{Outcome: RenameParticipantNotFound}
			return false
		}

		if hasPublished(ctx, tx, p.ID) {
			result = RenameParticipantResult{Outcome: RenameParticipantPublished}
			return false
		}

		if message, isReserved := reservedNameMessage(ctx, tx, newName, reserved); isReserved {
			result = RenameParticipantResult{Outcome: RenameParticipantNameReserved, Message: message}
			return false
		}

		_, err := tx.Exec(ctx, renameParticipantQuery, p.ID, newName)
		if isUniqueViolation(err) {
			result = RenameParticipantResult{Outcome: RenameParticipantNameTaken}
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error renaming participant: %w", err))
		}

		insertRegistryChange(ctx, tx, registryChange{
			Kind:            model.ActivityParticipantRenamed,
			ParticipantID:   null.IntFrom(p.ID),
			ParticipantName: null.StringFrom(p.Name),
			NewName:         null.StringFrom(newName),
		})

		result = RenameParticipantResult{Outcome: ParticipantRenamed}

		return true
	})

	return result
}

// Delete removes the participant and, by the delete rules of the foreign keys, everything it owns but its history:
// its publications, checks and deployments stay, with its name, and the deletion joins them. One that runs is kept.
func (this *ParticipantRepository) Delete(ctx context.Context, participantID int64) (outcome DeleteParticipantOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if _, exists := lockParticipant(ctx, tx, participantID, participantForUpdate); !exists {
			outcome = DeleteParticipantNotFound
			return false
		}

		var runs bool
		if err := tx.QueryRow(ctx, runsAnywhereQuery, participantID).Scan(&runs); err != nil {
			panic(fmt.Errorf("error checking whether the participant runs: %w", err))
		}

		if runs {
			outcome = DeleteParticipantRuns
			return false
		}

		var name string
		if err := tx.QueryRow(ctx, deleteParticipantQuery, participantID).Scan(&name); err != nil {
			panic(fmt.Errorf("error deleting participant: %w", err))
		}

		insertRegistryChange(ctx, tx, registryChange{Kind: model.ActivityParticipantDeleted, ParticipantName: null.StringFrom(name)})

		outcome = ParticipantDeleted

		return true
	})

	return outcome
}

func (this *ParticipantRepository) ListNames(ctx context.Context) []string {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listParticipantNamesQuery)
	if err != nil {
		panic(fmt.Errorf("error listing participant names: %w", err))
	}

	names, err := pgx.AppendRows(make([]string, 0), rows, pgx.RowTo[string])
	if err != nil {
		panic(fmt.Errorf("error listing participant names: %w", err))
	}

	return names
}

func (this *ParticipantRepository) HasPublished(ctx context.Context, participantID int64) bool {
	return hasPublished(ctx, PoolOf(ctx, this.databases), participantID)
}

// ReservedNameMessage says which protocol holds the name, if any.
func (this *ParticipantRepository) ReservedNameMessage(ctx context.Context, name string, reserved []ReservedNames) (message string, isReserved bool) {
	return reservedNameMessage(ctx, PoolOf(ctx, this.databases), name, reserved)
}

func (this *ParticipantRepository) HasContractForVersion(ctx context.Context, participantID int64, version string) bool {
	var exists bool

	if err := PoolOf(ctx, this.databases).QueryRow(ctx, hasContractForVersionQuery, participantID, version).Scan(&exists); err != nil {
		panic(fmt.Errorf("error checking contract version: %w", err))
	}

	return exists
}

func hasPublished(ctx context.Context, q Querier, participantID int64) (published bool) {
	if err := q.QueryRow(ctx, hasPublishedQuery, participantID).Scan(&published); err != nil {
		panic(fmt.Errorf("error checking whether the participant published: %w", err))
	}

	return published
}

func reservedNameMessage(ctx context.Context, q Querier, name string, reserved []ReservedNames) (message string, isReserved bool) {
	for _, names := range reserved {
		if message, isReserved := names.ReservedParticipantName(ctx, q, name); isReserved {
			return message, true
		}
	}

	return "", false
}
