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

		for _, names := range reserved {
			if message, isReserved := names.ReservedParticipantName(ctx, tx, p.Name); isReserved {
				result = CreateParticipantResult{Outcome: ParticipantNameReserved, Message: message}
				return false
			}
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

// Delete removes the participant and, by the delete rules of the foreign keys, everything it owns but its history:
// its publications, checks and deployments stay, with its name, and the deletion joins them.
func (this *ParticipantRepository) Delete(ctx context.Context, participantID int64) (deleted bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if !lockParticipant(ctx, tx, participantID, participantForUpdate) {
			return false
		}

		var name string
		if err := tx.QueryRow(ctx, deleteParticipantQuery, participantID).Scan(&name); err != nil {
			panic(fmt.Errorf("error deleting participant: %w", err))
		}

		insertRegistryChange(ctx, tx, registryChange{Kind: model.ActivityParticipantDeleted, ParticipantName: null.StringFrom(name)})

		deleted = true

		return true
	})

	return deleted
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

func (this *ParticipantRepository) HasContractForVersion(ctx context.Context, participantID int64, version string) bool {
	var exists bool

	if err := PoolOf(ctx, this.databases).QueryRow(ctx, hasContractForVersionQuery, participantID, version).Scan(&exists); err != nil {
		panic(fmt.Errorf("error checking contract version: %w", err))
	}

	return exists
}
