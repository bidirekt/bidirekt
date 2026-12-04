package repository

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/jackc/pgx/v5"
)

const (
	insertSchemaQuery = `
		INSERT INTO schemas
			(participant_id, namespace, name)
		VALUES
			($1, $2, $3)
		RETURNING id
	`

	findSchemaIDsByParticipantQuery = `
		SELECT id, namespace, name FROM schemas WHERE participant_id = $1
	`

	insertFieldQuery = `
		INSERT INTO fields
			(schema_id, path)
		VALUES
			($1, $2)
		RETURNING id
	`

	findFieldIDsBySchemaQuery = `
		SELECT id, schema_id, path FROM fields WHERE schema_id = ANY($1)
	`

	schemasAtContractQuery = `
		SELECT s.namespace, s.name, f.path, COALESCE(fv.type, ''), fv.optional, fv.nullable, COALESCE(fv.ref, ''), fv.members,
			COALESCE(fv.scalar, ''), COALESCE(fv.arguments, '')
		FROM contracts c
		JOIN schemas s ON s.participant_id = c.participant_id
		JOIN LATERAL (
			SELECT change_type
			FROM schema_versions
			WHERE schema_id = s.id AND contract_id <= c.id
			ORDER BY contract_id DESC
			LIMIT 1
		) sv ON true
		JOIN fields f ON f.schema_id = s.id
		JOIN LATERAL (
			SELECT type, optional, nullable, ref, members, scalar, arguments, change_type
			FROM field_versions
			WHERE field_id = f.id AND contract_id <= c.id
			ORDER BY contract_id DESC
			LIMIT 1
		) fv ON true
		WHERE c.id = $1
		  AND sv.change_type = 'added'
		  AND fv.change_type <> 'removed'
	`
)

type schemaCatalogs map[int64]map[string]model.Schemas

type schemaName struct {
	namespace string
	name      string
}

type fieldPath struct {
	schemaID int64
	path     string
}

func (this *ContractRepository) loadSchemasAt(
	ctx context.Context,
	q Querier,
	catalogs schemaCatalogs,
	contractID int64,
) map[string]model.Schemas {
	if schemas, loaded := catalogs[contractID]; loaded {
		return schemas
	}

	rows, err := q.Query(ctx, schemasAtContractQuery, contractID)
	if err != nil {
		panic(fmt.Errorf("error loading schemas: %w", err))
	}

	defer rows.Close()

	schemas := map[string]model.Schemas{}

	for rows.Next() {
		var namespace, name, path string
		var field model.Field

		if err := rows.Scan(&namespace, &name, &path, &field.Type, &field.Optional, &field.Nullable, &field.Ref, &field.Members, &field.Scalar, &field.Arguments); err != nil {
			panic(fmt.Errorf("error scanning schema field: %w", err))
		}

		if schemas[namespace] == nil {
			schemas[namespace] = model.Schemas{}
		}

		if schemas[namespace][name] == nil {
			schemas[namespace][name] = model.Schema{}
		}

		schemas[namespace][name][path] = field
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading schemas: %w", err))
	}

	catalogs[contractID] = schemas

	return schemas
}

// insertSchemaChanges returns the id of every schema of the participant.
func (this *ContractRepository) insertSchemaChanges(
	ctx context.Context,
	tx pgx.Tx,
	contract *model.UploadedContract,
	changes map[string]map[string]model.SchemaChange,
) map[schemaName]int64 {
	schemaIDs := this.findSchemaIDsByName(ctx, tx, contract.ParticipantID)
	batch := &pgx.Batch{}

	for namespace, schemas := range changes {
		for name, change := range schemas {
			key := schemaName{namespace, name}
			if _, stored := schemaIDs[key]; change.Kind == model.ChangeAdded && !stored {
				batch.Queue(insertSchemaQuery, contract.ParticipantID, namespace, name).QueryRow(scanID(schemaIDs, key))
			}
		}
	}

	sendBatch(ctx, tx, batch, "schemas")

	var changedIDs []int64
	var versions [][]any

	for namespace, schemas := range changes {
		for name, change := range schemas {
			schemaID := schemaIDs[schemaName{namespace, name}]
			changedIDs = append(changedIDs, schemaID)

			if change.Kind != model.ChangeModified {
				versions = append(versions, []any{schemaID, contract.ID, string(change.Kind)})
			}
		}
	}

	copyRows(ctx, tx, "schema_versions", []string{"schema_id", "contract_id", "change_type"}, versions)
	this.insertFieldChanges(ctx, tx, contract.ID, changes, schemaIDs, this.findFieldIDsByPath(ctx, tx, changedIDs))

	return schemaIDs
}

func (this *ContractRepository) insertFieldChanges(
	ctx context.Context,
	tx pgx.Tx,
	contractID int64,
	changes map[string]map[string]model.SchemaChange,
	schemaIDs map[schemaName]int64,
	fieldIDs map[fieldPath]int64,
) {
	batch := &pgx.Batch{}

	for namespace, schemas := range changes {
		for name, change := range schemas {
			schemaID := schemaIDs[schemaName{namespace, name}]

			for path, fieldChange := range change.Fields {
				key := fieldPath{schemaID, path}
				if _, stored := fieldIDs[key]; fieldChange.Kind == model.ChangeAdded && !stored {
					batch.Queue(insertFieldQuery, schemaID, path).QueryRow(scanID(fieldIDs, key))
				}
			}
		}
	}

	sendBatch(ctx, tx, batch, "fields")

	var versions [][]any

	for namespace, schemas := range changes {
		for name, change := range schemas {
			schemaID := schemaIDs[schemaName{namespace, name}]

			for path, fieldChange := range change.Fields {
				field := fieldChange.After
				if fieldChange.Kind == model.ChangeRemoved {
					field = fieldChange.Before
				}

				versions = append(versions, []any{
					fieldIDs[fieldPath{schemaID, path}],
					contractID,
					null.NewString(field.Type, field.Type != ""),
					field.Optional,
					field.Nullable,
					null.NewString(field.Ref, field.Ref != ""),
					field.Members,
					null.NewString(field.Scalar, field.Scalar != ""),
					null.NewString(field.Arguments, field.Arguments != ""),
					string(fieldChange.Kind),
				})
			}
		}
	}

	copyRows(ctx, tx, "field_versions",
		[]string{"field_id", "contract_id", "type", "optional", "nullable", "ref", "members", "scalar", "arguments", "change_type"},
		versions)
}

func (this *ContractRepository) findSchemaIDsByName(ctx context.Context, tx pgx.Tx, participantID int64) map[schemaName]int64 {
	rows, err := tx.Query(ctx, findSchemaIDsByParticipantQuery, participantID)
	if err != nil {
		panic(fmt.Errorf("error loading schema ids: %w", err))
	}

	defer rows.Close()

	ids := make(map[schemaName]int64)

	for rows.Next() {
		var id int64
		var key schemaName

		if err := rows.Scan(&id, &key.namespace, &key.name); err != nil {
			panic(fmt.Errorf("error scanning schema id: %w", err))
		}

		ids[key] = id
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading schema ids: %w", err))
	}

	return ids
}

func (this *ContractRepository) findFieldIDsByPath(ctx context.Context, tx pgx.Tx, schemaIDs []int64) map[fieldPath]int64 {
	rows, err := tx.Query(ctx, findFieldIDsBySchemaQuery, schemaIDs)
	if err != nil {
		panic(fmt.Errorf("error loading field ids: %w", err))
	}

	defer rows.Close()

	ids := make(map[fieldPath]int64)

	for rows.Next() {
		var id int64
		var key fieldPath

		if err := rows.Scan(&id, &key.schemaID, &key.path); err != nil {
			panic(fmt.Errorf("error scanning field id: %w", err))
		}

		ids[key] = id
	}

	if err := rows.Err(); err != nil {
		panic(fmt.Errorf("error reading field ids: %w", err))
	}

	return ids
}
