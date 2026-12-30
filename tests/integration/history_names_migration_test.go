package integration_test

import (
	"context"
	"io/fs"
	"testing/fstest"

	"github.com/bidirekt/bidirekt/migrations"
	"github.com/bidirekt/bidirekt/pkg/migrator"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	historyNamesDatabase        = "history_names_backfill"
	historyNamesMigration       = "20261229130000_history_names.sql"
	historyNamesMigrationsTable = "public.schema_migrations"

	historyNamesEarlierData = `
INSERT INTO participants (id, name) VALUES (1, 'petstore_api'), (2, 'petstore_web');
INSERT INTO environments (id, name, position) VALUES (1, 'staging', 1), (2, 'production', 2);
INSERT INTO contracts (id, participant_id, checksum) VALUES (1, 1, 'a'), (2, 1, 'b'), (3, 2, 'a');
INSERT INTO contract_versions (id, participant_id, version, contract_id, contract_content) VALUES
  (11, 1, '1.0.0', 1, '[]'),
  (12, 1, '2.0.0', 2, '[]'),
  (13, 2, '1.0.0', 3, '[]');
INSERT INTO deployments (id, participant_id, version, environment_id, rollback) VALUES
  (1, 1, '1.0.0', 1, false),
  (2, 2, '1.0.0', 2, false),
  (3, 1, 'never-published', 2, false);
INSERT INTO compatibility_checks (id, participant_id, contract_id, version, environment_id, environment_name, deployable) VALUES
  (1, 1, 2, '2.0.0', 2, NULL, true),
  (2, 2, 3, '1.0.0', 2, 'live', true),
  (3, 2, 3, 'never-published', 1, NULL, true);
`
)

func (this *IntegrationSuite) openHistoryNamesDatabase(ctx context.Context) *pgxpool.Pool {
	_, err := this.Pool.Exec(ctx, `CREATE DATABASE `+historyNamesDatabase)
	this.Require().NoError(err)

	config := this.Pool.Config()
	config.ConnConfig.Database = historyNamesDatabase
	pool, err := pgxpool.NewWithConfig(ctx, config)
	this.Require().NoError(err)

	this.T().Cleanup(func() {
		pool.Close()
		_, err := this.Pool.Exec(ctx, `DROP DATABASE `+historyNamesDatabase+` WITH (FORCE)`)
		this.Require().NoError(err)
	})

	return pool
}

func (this *IntegrationSuite) migrationsBeforeHistoryNames() fs.FS {
	entries, err := fs.ReadDir(migrations.FS, ".")
	this.Require().NoError(err)

	earlier := fstest.MapFS{}
	for _, entry := range entries {
		if entry.Name() >= historyNamesMigration {
			continue
		}
		contents, err := fs.ReadFile(migrations.FS, entry.Name())
		this.Require().NoError(err)
		earlier[entry.Name()] = &fstest.MapFile{Data: contents}
	}

	return earlier
}

func (this *IntegrationSuite) TestHistoryNamesMigration_FillsEveryRowWithTodaysNamesAndItsPublication() {
	ctx := context.Background()
	pool := this.openHistoryNamesDatabase(ctx)
	_, err := migrator.New(pool, this.migrationsBeforeHistoryNames(), historyNamesMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)
	_, err = pool.Exec(ctx, historyNamesEarlierData)
	this.Require().NoError(err)

	_, err = migrator.New(pool, migrations.FS, historyNamesMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)

	list := func(query string) []string {
		rows, err := pool.Query(ctx, query)
		this.Require().NoError(err)
		found, err := pgx.AppendRows([]string{}, rows, pgx.RowTo[string])
		this.Require().NoError(err)

		return found
	}
	this.Equal([]string{
		"11 petstore_api",
		"12 petstore_api",
		"13 petstore_web",
	}, list(`SELECT concat_ws(' ', id, participant_name) FROM contract_versions ORDER BY id`))
	this.Equal([]string{
		"1 petstore_api staging 11",
		"2 petstore_web production 13",
		"3 petstore_api production none",
	}, list(`
		SELECT concat_ws(' ', id, participant_name, environment_name, COALESCE(contract_version_id::text, 'none'))
		FROM deployments ORDER BY id`))
	this.Equal([]string{
		"1 petstore_api production 12",
		"2 petstore_web live 13",
		"3 petstore_web staging none",
	}, list(`
		SELECT concat_ws(' ', id, participant_name, environment_name, COALESCE(contract_version_id::text, 'none'))
		FROM compatibility_checks ORDER BY id`))
	this.Equal([]string{
		"compatibility_checks.environment_name",
		"compatibility_checks.participant_name",
		"contract_versions.participant_name",
		"deployments.environment_name",
		"deployments.participant_name",
	}, list(`
		SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_name IN ('contract_versions', 'deployments', 'compatibility_checks')
			AND column_name IN ('participant_name', 'environment_name') AND is_nullable = 'NO'
		ORDER BY 1`))
}
