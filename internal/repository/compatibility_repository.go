package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	insertCompatibilityCheckQuery = `
		INSERT INTO compatibility_checks
			(participant_id, participant_name, contract_id, version, contract_version_id, environment_id, environment_name, deployable, report)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			(SELECT id FROM contract_versions WHERE participant_id = $1 AND version = $4),
			$5,
			$6,
			$7,
			$8
		)
		RETURNING id, created_at
	`

	insertCompatibilityCheckResultQuery = `
		INSERT INTO compatibility_check_results
			(check_id, counterpart_name, counterpart_participant_id, counterpart_version,
			 verdict_contract_id_one, verdict_contract_id_two, deployable, role)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`

	insertCompatibilityVerdictQuery = `
		INSERT INTO compatibility_verdicts
			(contract_id_one, contract_id_two, breaks)
		VALUES
			($1, $2, $3)
		ON CONFLICT DO NOTHING
	`

	selectCompatibilityChecks = `
		SELECT
			c.id, c.participant_id, c.participant_name, p.name, c.contract_id, c.version, c.contract_version_id,
			c.environment_id, c.environment_name, e.name, c.deployable, c.report, c.created_at
		FROM
			compatibility_checks c
			LEFT JOIN participants p ON p.id = c.participant_id
			LEFT JOIN environments e ON e.id = c.environment_id
	`

	listCompatibilityChecksQuery = selectCompatibilityChecks + `
		WHERE
			c.id = ANY($1)
	`

	listResultsOfChecksQuery = `
		SELECT
			r.id, r.check_id, r.counterpart_name, r.counterpart_participant_id, p.name, r.counterpart_version,
			r.verdict_contract_id_one, r.verdict_contract_id_two, r.deployable, COALESCE(r.role, '')
		FROM
			compatibility_check_results r
			LEFT JOIN participants p ON p.id = r.counterpart_participant_id
		WHERE
			r.check_id = ANY($1)
		ORDER BY
			r.check_id, r.counterpart_name COLLATE "C"
	`

	findCompatibilityVerdictQuery = `
		SELECT
			contract_id_one, contract_id_two, breaks, deployable, created_at
		FROM
			compatibility_verdicts
		WHERE
			contract_id_one = $1 AND contract_id_two = $2
	`
)

type CompatibilityRepository struct {
	databases Databases
}

func NewCompatibilityRepository(databases Databases) *CompatibilityRepository {
	return &CompatibilityRepository{databases: databases}
}

// RecordCheck stores nothing when the environment was deleted or renamed since it was read: the check carries its name.
func (this *CompatibilityRepository) RecordCheck(
	ctx context.Context,
	check *model.CompatibilityCheck,
	results []model.CompatibilityCheckResult,
	newVerdicts []model.CompatibilityVerdict,
) (environmentFound bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if name, exists := holdEnvironment(ctx, tx, check.Environment.ID.Int64); !exists || name != check.Environment.Name {
			return false
		}

		this.insertCheck(ctx, tx, check)

		for i := range newVerdicts {
			this.insertVerdict(ctx, tx, &newVerdicts[i])
		}

		for i := range results {
			results[i].CheckID = check.ID
			this.insertCheckResult(ctx, tx, &results[i])
		}

		environmentFound = true

		return true
	})

	return environmentFound
}

func (this *CompatibilityRepository) FindCheck(ctx context.Context, checkID int64) (*model.CompatibilityCheck, bool) {
	checks := this.ListChecks(ctx, []int64{checkID})
	if len(checks) == 0 {
		return nil, false
	}

	return &checks[0], true
}

func (this *CompatibilityRepository) ListChecks(ctx context.Context, checkIDs []int64) []model.CompatibilityCheck {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listCompatibilityChecksQuery, checkIDs)
	if err != nil {
		panic(fmt.Errorf("error listing compatibility checks: %w", err))
	}

	return collectCompatibilityChecks(rows)
}

func collectCompatibilityChecks(rows pgx.Rows) []model.CompatibilityCheck {
	checks, err := pgx.AppendRows(make([]model.CompatibilityCheck, 0), rows, func(row pgx.CollectableRow) (model.CompatibilityCheck, error) {
		var check model.CompatibilityCheck
		err := row.Scan(
			&check.ID,
			&check.Participant.ID,
			&check.Participant.Name,
			&check.Participant.CurrentName,
			&check.ContractID,
			&check.Version,
			&check.PublicationID,
			&check.Environment.ID,
			&check.Environment.Name,
			&check.Environment.CurrentName,
			&check.Deployable,
			&check.Report,
			&check.CreatedAt,
		)
		return check, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning compatibility checks: %w", err))
	}

	return checks
}

func (this *CompatibilityRepository) ListResultsOfChecks(ctx context.Context, checkIDs []int64) map[int64][]model.CompatibilityCheckResult {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, listResultsOfChecksQuery, checkIDs)
	if err != nil {
		panic(fmt.Errorf("error listing results of checks: %w", err))
	}

	results, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.CompatibilityCheckResult, error) {
		var result model.CompatibilityCheckResult
		err := row.Scan(
			&result.ID,
			&result.CheckID,
			&result.CounterpartName,
			&result.CounterpartParticipantID,
			&result.CounterpartCurrentName,
			&result.CounterpartVersion,
			&result.VerdictContractIDOne,
			&result.VerdictContractIDTwo,
			&result.Deployable,
			&result.Role,
		)
		return result, err
	})
	if err != nil {
		panic(fmt.Errorf("error scanning results of checks: %w", err))
	}

	resultsByCheck := make(map[int64][]model.CompatibilityCheckResult, len(checkIDs))
	for _, result := range results {
		resultsByCheck[result.CheckID] = append(resultsByCheck[result.CheckID], result)
	}

	return resultsByCheck
}

func (this *CompatibilityRepository) ListBreakingCounterparts(ctx context.Context, checkIDs []int64) map[int64]model.BlockingCounterparts {
	breaking := make(map[int64]model.BlockingCounterparts, len(checkIDs))
	if len(checkIDs) == 0 {
		return breaking
	}

	for checkID, results := range this.ListResultsOfChecks(ctx, checkIDs) {
		breaking[checkID] = model.ToBlockingCounterparts(results)
	}

	return breaking
}

func (this *CompatibilityRepository) GetVerdict(
	ctx context.Context,
	one, two int64,
) (*model.CompatibilityVerdict, bool) {
	contractIDOne, contractIDTwo := model.OrderContractPair(one, two)

	verdict := &model.CompatibilityVerdict{}
	var breaks []byte

	err := PoolOf(ctx, this.databases).QueryRow(ctx, findCompatibilityVerdictQuery, contractIDOne, contractIDTwo).Scan(
		&verdict.ContractIDOne,
		&verdict.ContractIDTwo,
		&breaks,
		&verdict.Deployable,
		&verdict.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding compatibility verdict: %w", err))
	}

	if err := json.Unmarshal(breaks, &verdict.Breaks); err != nil {
		panic(fmt.Errorf("error decoding compatibility verdict breaks: %w", err))
	}

	return verdict, true
}

func (this *CompatibilityRepository) insertCheck(
	ctx context.Context,
	tx pgx.Tx,
	check *model.CompatibilityCheck,
) {
	if err := tx.QueryRow(
		ctx,
		insertCompatibilityCheckQuery,
		check.Participant.ID,
		check.Participant.Name,
		check.ContractID,
		check.Version,
		check.Environment.ID,
		check.Environment.Name,
		check.Deployable,
		check.Report,
	).Scan(&check.ID, &check.CreatedAt); err != nil {
		panic(fmt.Errorf("error inserting compatibility check: %w", err))
	}
}

func (this *CompatibilityRepository) insertCheckResult(
	ctx context.Context,
	tx pgx.Tx,
	result *model.CompatibilityCheckResult,
) {
	if err := tx.QueryRow(
		ctx,
		insertCompatibilityCheckResultQuery,
		result.CheckID,
		result.CounterpartName,
		result.CounterpartParticipantID,
		result.CounterpartVersion,
		result.VerdictContractIDOne,
		result.VerdictContractIDTwo,
		result.Deployable,
		result.Role,
	).Scan(&result.ID); err != nil {
		panic(fmt.Errorf("error inserting compatibility check result: %w", err))
	}
}

func (this *CompatibilityRepository) insertVerdict(
	ctx context.Context,
	tx pgx.Tx,
	verdict *model.CompatibilityVerdict,
) {
	contractIDOne, contractIDTwo := model.OrderContractPair(verdict.ContractIDOne, verdict.ContractIDTwo)

	breaks, err := json.Marshal(verdict.Breaks)
	if err != nil {
		panic(fmt.Errorf("error encoding compatibility verdict breaks: %w", err))
	}

	if _, err := tx.Exec(
		ctx,
		insertCompatibilityVerdictQuery,
		contractIDOne,
		contractIDTwo,
		breaks,
	); err != nil {
		panic(fmt.Errorf("error inserting compatibility verdict: %w", err))
	}
}
