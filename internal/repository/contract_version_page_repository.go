package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	findContractVersionQuery = `
		SELECT
			cv.id, p.id, p.name, p.decommissioned, cv.version, cv.contract_content, cv.created_at,
			l.participant_id IS NOT NULL
		FROM
			contract_versions cv
			JOIN participants p ON p.id = cv.participant_id
			LEFT JOIN latest_contract_versions l ON l.participant_id = p.id AND l.version = cv.version
		WHERE
			p.name = $1 AND cv.version = $2
	`

	findPublicationQuery = `
		SELECT
			cv.id, cv.participant_id, cv.participant_name, p.name, cv.version, cv.contract_content, cv.created_at
		FROM
			contract_versions cv
			LEFT JOIN participants p ON p.id = cv.participant_id
		WHERE
			cv.id = $1
	`
)

type ContractVersionPageRepository struct {
	databases Databases
}

func NewContractVersionPageRepository(databases Databases) *ContractVersionPageRepository {
	return &ContractVersionPageRepository{databases: databases}
}

func (this *ContractVersionPageRepository) FindContractVersion(ctx context.Context, participantName, version string) (*model.ContractVersion, bool) {
	contractVersion := &model.ContractVersion{}
	var contractContent string

	err := PoolOf(ctx, this.databases).QueryRow(ctx, findContractVersionQuery, participantName, version).Scan(
		&contractVersion.ID,
		&contractVersion.ParticipantID,
		&contractVersion.ParticipantName,
		&contractVersion.Decommissioned,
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

func (this *ContractVersionPageRepository) FindPublication(ctx context.Context, publicationID int64) (*model.Publication, bool) {
	publication := &model.Publication{}
	var contractContent string

	err := PoolOf(ctx, this.databases).QueryRow(ctx, findPublicationQuery, publicationID).Scan(
		&publication.ID,
		&publication.Participant.ID,
		&publication.Participant.Name,
		&publication.Participant.CurrentName,
		&publication.Version,
		&contractContent,
		&publication.PublishedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	if err != nil {
		panic(fmt.Errorf("error finding publication: %w", err))
	}

	publication.Files = toContractFiles(contractContent)

	return publication, true
}
