package repository

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const (
	loadContractContentForVersionQuery = `
		SELECT contract_content
		FROM contract_versions
		WHERE participant_id = $1 AND version = $2
	`

	insertContractQuery = `
		INSERT INTO contracts
			(participant_id, checksum)
		VALUES
			($1, $2)
		RETURNING id
	`

	insertContractVersionQuery = `
		INSERT INTO contract_versions
			(participant_id, participant_name, version, contract_id, contract_content)
		VALUES
			($1, $2, $3, $4, $5)
	`

	aliasVersionToSnapshotQuery = `
		INSERT INTO contract_versions
			(participant_id, participant_name, version, contract_id, contract_content)
		SELECT $1, $2, $3, id, $5 FROM contracts WHERE participant_id = $1 AND checksum = $4
	`

	insertResourceQuery = `
		INSERT INTO resources
			(
				participant_id,
				direction,
				protocol,
				body_role,
				consumed_provider,
				provider_hash,
				consumer_hash
			)
		VALUES
			($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`

	findResourceIDsByHashQuery = `
		SELECT provider_hash, id FROM resources WHERE direction = 'provides' AND provider_hash = ANY($1)
		UNION ALL
		SELECT consumer_hash, id FROM resources WHERE direction = 'consumes' AND consumer_hash = ANY($2)
	`
)

var (
	getLatestSnapshotByParticipantID = `
		SELECT
			c.id,
			(SELECT version FROM contract_versions WHERE contract_id = c.id ORDER BY id DESC LIMIT 1),` + resourceColumns("r.change_type") + `
		FROM contracts c
		JOIN participants pa ON pa.id = c.participant_id
		` + contractResourcesJoin(" AND rv.change_type = 'added'") + `
		` + resourceBodiesJoin("c.id") + `
		WHERE c.participant_id = $1
		  AND c.id = (SELECT MAX(id) FROM contracts WHERE participant_id = pa.id)
		ORDER BY r.id
	`

	contractVersionTreeQuery = `
		SELECT
			c.id,
			cv.version,` + resourceColumns("r.change_type") + `
		FROM contract_versions cv
		JOIN contracts c ON c.id = cv.contract_id
		JOIN participants pa ON pa.id = cv.participant_id
		` + contractResourcesJoin("") + `
		` + resourceBodiesJoin("c.id") + `
	`

	getContractByNameAndVersion = contractVersionTreeQuery + `
		WHERE pa.name = $1
		  AND cv.version = $2
		ORDER BY r.id
	`

	getContractByIDAndVersion = contractVersionTreeQuery + `
		WHERE cv.contract_id = $1
		  AND cv.version = $2
		ORDER BY r.id
	`
)

type ContractRepository struct {
	databases  Databases
	tables     map[model.Protocol]ProtocolTable
	extensions []ContractExtensionStore
}

func NewContractRepository(databases Databases, protocols Protocols) *ContractRepository {
	return &ContractRepository{databases: databases, tables: toProtocolTables(protocols.Tables), extensions: protocols.Extensions}
}

func (this *ContractRepository) loadFilesForVersion(ctx context.Context, tx pgx.Tx, participantID int64, version string) ([]model.ContractFile, bool) {
	var contractContent string

	err := tx.QueryRow(ctx, loadContractContentForVersionQuery, participantID, version).Scan(&contractContent)
	if err == nil {
		return toContractFiles(contractContent), true
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	panic(fmt.Errorf("error loading contract content for version: %w", err))
}

func (this *ContractRepository) Publish(
	ctx context.Context,
	contract *model.UploadedContract,
	diff func(*model.PersistedContract) model.ContractDiff,
	sameContent func(stored []model.ContractFile) bool,
) (result PublishResult) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		// The hashes and the publication carry the name, so one renamed since it was read is not published under the old one.
		if name, exists := lockParticipant(ctx, tx, contract.ParticipantID, participantForNoKeyUpdate); !exists || name != contract.ParticipantName {
			result = PublishResult{Outcome: PublishParticipantNotFound}
			return false
		}

		if isDecommissioned(ctx, tx, contract.ParticipantID) {
			result = PublishResult{Outcome: PublishDecommissioned}
			return false
		}

		if refusal, refused := this.refuseExtensions(ctx, tx, contract.Extensions); refused {
			result = PublishResult{Outcome: PublishRefused, Refusal: refusal}
			return false
		}

		if stored, exists := this.loadFilesForVersion(ctx, tx, contract.ParticipantID, contract.Version); exists {
			if !sameContent(stored) {
				result = PublishResult{Outcome: PublishConflicted}
				return false
			}

			result = PublishResult{Outcome: Published}
			return false
		}

		if !this.aliasVersionToSnapshot(ctx, tx, contract) {
			if current, exists := this.latestSnapshot(ctx, tx, contract.ParticipantID); exists {
				this.insertSnapshot(ctx, tx, contract, diff(current), current.Resources)
			} else {
				this.insertSnapshot(ctx, tx, contract, firstSnapshotDiff(contract), nil)
			}
		}

		result = PublishResult{Outcome: Published}

		return true
	})

	return result
}

func (this *ContractRepository) insertSnapshot(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
	diff model.ContractDiff,
	currentResources map[string]model.PersistedResource,
) {
	this.insertContract(ctx, tx, contract)
	this.insertContractVersion(ctx, tx, contract)
	this.insertExtensions(ctx, tx, contract)

	schemaIDs := this.insertSchemaChanges(ctx, tx, contract, diff.Schemas)
	resourceIDs := this.insertResourceChanges(ctx, tx, contract, diff.Resources, currentResources)

	this.insertResourceBodies(ctx, tx, contract, schemaIDs, resourceIDs)
}

func firstSnapshotDiff(contract *model.UploadedContract) model.ContractDiff {
	diff := model.ContractDiff{
		Resources: make(map[string]model.ChangeKind, len(contract.Resources)),
		Schemas:   make(map[string]map[string]model.SchemaChange, len(contract.Schemas)),
	}

	for hash := range contract.Resources {
		diff.Resources[hash] = model.ChangeAdded
	}

	for namespace, schemas := range contract.Schemas {
		diff.Schemas[namespace] = make(map[string]model.SchemaChange, len(schemas))

		for name, schema := range schemas {
			fields := make(map[string]model.FieldChange, len(schema))
			for path, field := range schema {
				fields[path] = model.FieldChange{Kind: model.ChangeAdded, After: field}
			}

			diff.Schemas[namespace][name] = model.SchemaChange{Kind: model.ChangeAdded, Fields: fields}
		}
	}

	return diff
}

// aliasVersionToSnapshot points a new version at an existing snapshot with the same
// content, reporting whether one matched. The alias still stamps its own contract content:
// the files are a property of the version, not of the snapshot they resolve to.
func (this *ContractRepository) aliasVersionToSnapshot(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
) bool {
	tag, err := tx.Exec(
		ctx,
		aliasVersionToSnapshotQuery,
		contract.ParticipantID,
		contract.ParticipantName,
		contract.Version,
		contract.Checksum(),
		toContractContent(contract.Files),
	)
	if err != nil {
		panic(fmt.Errorf("error aliasing version to snapshot: %w", err))
	}

	return tag.RowsAffected() > 0
}

func (this *ContractRepository) insertContractVersion(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
) {
	if _, err := tx.Exec(
		ctx,
		insertContractVersionQuery,
		contract.ParticipantID,
		contract.ParticipantName,
		contract.Version,
		contract.ID,
		toContractContent(contract.Files),
	); err != nil {
		panic(fmt.Errorf("error inserting contract version: %w", err))
	}
}

func (this *ContractRepository) insertContract(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
) {
	if err := tx.QueryRow(
		ctx,
		insertContractQuery,
		contract.ParticipantID,
		contract.Checksum(),
	).Scan(&contract.ID); err != nil {
		panic(fmt.Errorf("error inserting contract: %w", err))
	}
}

// insertResourceChanges returns the id of every resource of the snapshot and of every removed resource, by hash.
func (this *ContractRepository) insertResourceChanges(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
	changes map[string]model.ChangeKind,
	currentResources map[string]model.PersistedResource,
) map[string]int64 {
	hashes := make(map[model.Direction][]string)
	for hash, resource := range contract.Resources {
		hashes[resource.Direction] = append(hashes[resource.Direction], hash)
	}

	for hash, kind := range changes {
		if kind == model.ChangeRemoved {
			direction := currentResources[hash].Direction
			hashes[direction] = append(hashes[direction], hash)
		}
	}

	ids := this.findResourceIDsByHash(ctx, tx, hashes[model.Provides], hashes[model.Consumes])
	this.insertAddedResources(ctx, tx, contract, changes, ids)

	versions := make([][]any, 0, len(changes))
	for hash, kind := range changes {
		versions = append(versions, []any{ids[hash], contract.ID, string(kind)})
	}

	copyRows(ctx, tx, "resource_versions", []string{"resource_id", "contract_id", "change_type"}, versions)

	return ids
}

func (this *ContractRepository) insertAddedResources(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
	changes map[string]model.ChangeKind,
	ids map[string]int64,
) {
	var inserted []string
	batch := &pgx.Batch{}

	for hash, kind := range changes {
		if _, stored := ids[hash]; kind != model.ChangeAdded || stored {
			continue
		}

		resource := contract.Resources[hash]
		inserted = append(inserted, hash)
		batch.Queue(
			insertResourceQuery,
			contract.ParticipantID,
			resource.Direction.String(),
			resource.Protocol.String(),
			resource.Body.String(),
			resource.ConsumedProvider,
			resource.ProviderHash(),
			null.NewString(resource.ConsumerHash(), resource.IsConsumer()),
		).QueryRow(scanID(ids, hash))
	}

	sendBatch(ctx, tx, batch, "resources")

	identities := make(map[model.Protocol]map[int64]model.ResourceIdentity)
	for _, hash := range inserted {
		resource := contract.Resources[hash]
		if identities[resource.Protocol] == nil {
			identities[resource.Protocol] = make(map[int64]model.ResourceIdentity)
		}

		identities[resource.Protocol][ids[hash]] = resource.Identity
	}

	for protocol, byID := range identities {
		firstID := slices.Min(slices.Collect(maps.Keys(byID)))
		this.tableOf(strconv.FormatInt(firstID, 10), protocol).Insert(ctx, tx, byID)
	}
}

func (this *ContractRepository) findResourceIDsByHash(
	ctx context.Context,
	tx pgx.Tx,
	providerHashes []string,
	consumerHashes []string,
) map[string]int64 {
	rows, err := tx.Query(ctx, findResourceIDsByHashQuery, providerHashes, consumerHashes)
	if err != nil {
		panic(fmt.Errorf("error looking up resource ids: %w", err))
	}

	defer rows.Close()

	ids := make(map[string]int64, len(providerHashes)+len(consumerHashes))

	for rows.Next() {
		var hash string
		var id int64

		if err := rows.Scan(&hash, &id); err != nil {
			panic(fmt.Errorf("error scanning resource id: %w", err))
		}

		ids[hash] = id
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading resource ids: %w", err))
	}

	return ids
}

func (this *ContractRepository) insertResourceBodies(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
	schemaIDs map[schemaName]int64,
	resourceIDs map[string]int64,
) {
	var bodies [][]any

	for hash, resource := range contract.Resources {
		for _, body := range resource.Bodies {
			schemaID := null.NewInt(schemaIDs[schemaName{body.Namespace, body.SchemaName.String}], body.SchemaName.Valid)
			bodies = append(bodies, []any{resourceIDs[hash], contract.ID, body.Source, schemaID})
		}
	}

	copyRows(ctx, tx, "resource_bodies", []string{"resource_id", "contract_id", "source", "schema_id"}, bodies)
}

func scanID[K comparable](ids map[K]int64, key K) func(pgx.Row) error {
	return func(row pgx.Row) error {
		var id int64
		if err := row.Scan(&id); err != nil {
			return err
		}

		ids[key] = id

		return nil
	}
}

func sendBatch(ctx context.Context, tx pgx.Tx, batch *pgx.Batch, rows string) {
	if batch.Len() == 0 {
		return
	}

	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		panic(fmt.Errorf("error inserting %s: %w", rows, err))
	}
}

func copyRows(ctx context.Context, tx pgx.Tx, table string, columns []string, rows [][]any) {
	if len(rows) == 0 {
		return
	}

	if _, err := tx.CopyFrom(ctx, pgx.Identifier{table}, columns, pgx.CopyFromRows(rows)); err != nil {
		panic(fmt.Errorf("error copying into %s: %w", table, err))
	}
}

func (this *ContractRepository) GetLatestSnapshotByParticipantID(
	ctx context.Context,
	participantID int64,
) (*model.PersistedContract, bool) {
	return this.latestSnapshot(ctx, PoolOf(ctx, this.databases), participantID)
}

func (this *ContractRepository) latestSnapshot(
	ctx context.Context,
	q Querier,
	participantID int64,
) (*model.PersistedContract, bool) {
	rows, err := q.Query(ctx, getLatestSnapshotByParticipantID, participantID)
	if err != nil {
		panic(fmt.Errorf("error loading contract tree: %w", err))
	}

	return this.withSchemasAndExtensions(ctx, q, this.toPersistedContractTree(ctx, q, rows))
}

func (this *ContractRepository) GetContractByNameAndVersion(
	ctx context.Context,
	participantName string,
	version string,
) (*model.PersistedContract, bool) {
	pool := PoolOf(ctx, this.databases)
	rows, err := pool.Query(ctx, getContractByNameAndVersion, participantName, version)
	if err != nil {
		panic(fmt.Errorf("error loading contract tree by name and version: %w", err))
	}

	return this.withSchemasAndExtensions(ctx, pool, this.toPersistedContractTree(ctx, pool, rows))
}

func (this *ContractRepository) GetContractByIDAndVersion(
	ctx context.Context,
	contractID int64,
	version string,
) *model.PersistedContract {
	pool := PoolOf(ctx, this.databases)
	rows, err := pool.Query(ctx, getContractByIDAndVersion, contractID, version)
	if err != nil {
		panic(fmt.Errorf("error loading contract tree by id and version: %w", err))
	}

	contract, found := this.withSchemasAndExtensions(ctx, pool, this.toPersistedContractTree(ctx, pool, rows))
	if !found {
		panic(fmt.Errorf("contract %d has no version %q", contractID, version))
	}

	return contract
}

func (this *ContractRepository) withSchemasAndExtensions(
	ctx context.Context,
	q Querier,
	contract *model.PersistedContract,
) (*model.PersistedContract, bool) {
	if contract == nil {
		return nil, false
	}

	contract.Schemas = this.loadSchemasAt(ctx, q, schemaCatalogs{}, contract.ID)
	contract.Extensions = this.loadExtensions(ctx, q, contract.ID)

	for hash, resource := range contract.Resources {
		resource.Schemas = model.CatalogFor(contract.Schemas, resource.Bodies)
		contract.Resources[hash] = resource
	}

	return contract, true
}

func (this *ContractRepository) toPersistedContractTree(ctx context.Context, q Querier, rows pgx.Rows) *model.PersistedContract {
	tableRows := scanTableRows(rows)
	if len(tableRows) == 0 {
		return nil
	}

	contract := tableRows[0].toPersistedContractModel()

	resourceRows := slices.DeleteFunc(tableRows, func(row tableRow) bool { return !row.ResourceID.Valid })
	identities := this.identitiesOf(ctx, q, resourceRows)

	for _, row := range resourceRows {
		resource := row.toResourceModel(identities[row.ResourceID.Int64])
		contract.Resources[resource.PrimaryHash()] = resource
	}

	return contract
}
