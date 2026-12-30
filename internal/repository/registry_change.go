package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const insertRegistryChangeQuery = `
	INSERT INTO registry_changes
		(kind, participant_id, participant_name, environment_id, environment_name, new_name, created_at)
	VALUES
		($1, $2, $3, $4, $5, $6, clock_timestamp())
`

type registryChange struct {
	Kind            model.ActivityKind
	ParticipantID   null.Int
	ParticipantName null.String
	EnvironmentID   null.Int
	EnvironmentName null.String
	NewName         null.String
}

// insertRegistryChange dates the change by the clock, as deployments are: the start of the transaction can be earlier
// than a deployment it waited for.
func insertRegistryChange(ctx context.Context, tx pgx.Tx, change registryChange) {
	_, err := tx.Exec(
		ctx,
		insertRegistryChangeQuery,
		change.Kind,
		change.ParticipantID,
		change.ParticipantName,
		change.EnvironmentID,
		change.EnvironmentName,
		change.NewName,
	)
	if err != nil {
		panic(fmt.Errorf("error inserting %s change: %w", change.Kind, err))
	}
}
