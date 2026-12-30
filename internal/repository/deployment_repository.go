package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	insertDeploymentQuery = `
		INSERT INTO deployments
			(participant_id, participant_name, version, contract_version_id, environment_id, environment_name, rollback, deployed_at)
		SELECT
			$1,
			$2,
			$3,
			(SELECT id FROM contract_versions WHERE participant_id = $1 AND version = $3),
			$4,
			$5,
			EXISTS (
				SELECT 1 FROM deployments
				WHERE participant_id = $1 AND environment_id = $4 AND version = $3
				  AND deployed_at > COALESCE((
					SELECT MAX(created_at) FROM registry_changes
					WHERE participant_id = $1 AND environment_id = $4 AND kind = 'participant_decommissioned'
				  ), '-infinity')
			),
			clock_timestamp()
		WHERE NOT EXISTS (
			SELECT 1 FROM current_deployments
			WHERE participant_id = $1 AND environment_id = $4 AND version = $3
		)
		RETURNING id, rollback, deployed_at
	`

	upsertCurrentDeploymentQuery = `
		INSERT INTO current_deployments
			(participant_id, environment_id, version, contract_id, deployed_at)
		VALUES (
			$1,
			$2,
			$3,
			(SELECT contract_id FROM contract_versions WHERE participant_id = $1 AND version = $3),
			$4
		)
		ON CONFLICT (participant_id, environment_id) DO UPDATE SET
			version = EXCLUDED.version,
			contract_id = EXCLUDED.contract_id,
			deployed_at = EXCLUDED.deployed_at
	`

	currentDeploymentInEnvQuery = `
		SELECT version, contract_id
		FROM current_deployments
		WHERE participant_id = $1 AND environment_id = $2
	`
)

type DeploymentRepository struct {
	databases Databases
}

func NewDeploymentRepository(databases Databases) *DeploymentRepository {
	return &DeploymentRepository{databases: databases}
}

func (this *DeploymentRepository) Insert(ctx context.Context, d *model.Deployment) (outcome InsertDeploymentOutcome) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		lockParticipant(ctx, tx, d.Participant.ID.Int64, participantForNoKeyUpdate)

		if isDecommissioned(ctx, tx, d.Participant.ID.Int64) {
			outcome = DeploymentDecommissioned
			return false
		}

		// The deployment carries the name, so one to an environment renamed since it was read is not recorded under the old one.
		if name, exists := holdEnvironment(ctx, tx, d.Environment.ID.Int64); !exists || name != d.Environment.Name {
			outcome = DeploymentEnvironmentNotFound
			return false
		}

		if isDecommissionedIn(ctx, tx, d.Participant.ID.Int64, d.Environment.ID.Int64) {
			outcome = DeploymentDecommissionedInEnvironment
			return false
		}

		err := tx.QueryRow(
			ctx,
			insertDeploymentQuery,
			d.Participant.ID,
			d.Participant.Name,
			d.Version,
			d.Environment.ID,
			d.Environment.Name,
		).Scan(&d.ID, &d.Rollback, &d.DeployedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = DeploymentAlreadyCurrent
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting deployment: %w", err))
		}

		if _, err := tx.Exec(
			ctx,
			upsertCurrentDeploymentQuery,
			d.Participant.ID,
			d.Environment.ID,
			d.Version,
			d.DeployedAt,
		); err != nil {
			panic(fmt.Errorf("error upserting current deployment: %w", err))
		}

		outcome = DeploymentInserted

		return true
	})

	return outcome
}

func (this *DeploymentRepository) CurrentDeploymentInEnv(
	ctx context.Context,
	participantID int64,
	environmentID int64,
) (version string, contractID int64, deployed bool) {
	err := PoolOf(ctx, this.databases).QueryRow(ctx, currentDeploymentInEnvQuery, participantID, environmentID).Scan(&version, &contractID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, false
	}

	if err != nil {
		panic(fmt.Errorf("error loading current deployment in env: %w", err))
	}

	return version, contractID, true
}
