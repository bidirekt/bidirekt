package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const findContractVersionQuery = `
	SELECT
		cv.id, p.id, p.name, cv.version, cv.contract_content, cv.created_at,
		l.participant_id IS NOT NULL
	FROM
		contract_versions cv
		JOIN participants p ON p.id = cv.participant_id
		LEFT JOIN latest_contract_versions l ON l.participant_id = p.id AND l.version = cv.version
	WHERE
		p.name = $1 AND cv.version = $2
`

type ContractVersionPageRepository struct {
	pool *pgxpool.Pool
}

func NewContractVersionPageRepository(pool *pgxpool.Pool) *ContractVersionPageRepository {
	return &ContractVersionPageRepository{pool: pool}
}

func (this *ContractVersionPageRepository) FindContractVersion(ctx context.Context, participantName, version string) (*model.ContractVersion, bool) {
	contractVersion := &model.ContractVersion{}
	var contractContent string

	err := this.pool.QueryRow(ctx, findContractVersionQuery, participantName, version).Scan(
		&contractVersion.ID,
		&contractVersion.ParticipantID,
		&contractVersion.ParticipantName,
		&contractVersion.Version,
		&contractContent,
		&contractVersion.CreatedAt,
		&contractVersion.Newest,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding contract version: %w", err))
	}

	contractVersion.Files = toContractFiles(contractContent)

	return contractVersion, true
}
