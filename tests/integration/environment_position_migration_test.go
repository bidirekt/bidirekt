package integration_test

import (
	"context"
	"io/fs"

	"github.com/bidirekt/bidirekt/migrations"
	"github.com/bidirekt/bidirekt/pkg/migrator"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	environmentPositionDatabase        = "environment_position_backfill"
	environmentPositionMigration       = "20261201120000_environment_position.sql"
	environmentPositionMigrationsTable = "public.schema_migrations"
)

type migrationsBeforeEnvironmentPosition struct {
	fs.FS
}

func (this migrationsBeforeEnvironmentPosition) Open(name string) (fs.File, error) {
	if name == environmentPositionMigration {
		return nil, fs.ErrNotExist
	}

	return this.FS.Open(name)
}

func (this migrationsBeforeEnvironmentPosition) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(this.FS, name)
	if err != nil {
		return nil, err
	}

	visible := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() != environmentPositionMigration {
			visible = append(visible, entry)
		}
	}

	return visible, nil
}

func (this *IntegrationSuite) TestEnvironmentPositionMigration_ExistingEnvironmentsKeepTheOrderTheyWereCreatedIn() {
	ctx := context.Background()

	_, err := this.Pool.Exec(ctx, `DROP DATABASE IF EXISTS `+environmentPositionDatabase+` WITH (FORCE)`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(ctx, `CREATE DATABASE `+environmentPositionDatabase)
	this.Require().NoError(err)

	config := this.Pool.Config()
	config.ConnConfig.Database = environmentPositionDatabase
	pool, err := pgxpool.NewWithConfig(ctx, config)
	this.Require().NoError(err)
	defer func() {
		pool.Close()
		_, err := this.Pool.Exec(ctx, `DROP DATABASE `+environmentPositionDatabase+` WITH (FORCE)`)
		this.Require().NoError(err)
	}()

	_, err = migrator.New(pool, migrationsBeforeEnvironmentPosition{FS: migrations.FS}, environmentPositionMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)
	_, err = pool.Exec(ctx, `INSERT INTO environments (name) VALUES ('staging'), ('dev'), ('production')`)
	this.Require().NoError(err)

	_, err = migrator.New(pool, migrations.FS, environmentPositionMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)

	rows, err := pool.Query(ctx, `SELECT name, position FROM environments ORDER BY position`)
	this.Require().NoError(err)
	type positioned struct {
		Name     string
		Position int
	}
	environments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[positioned])
	this.Require().NoError(err)
	this.Equal([]positioned{{"staging", 1}, {"dev", 2}, {"production", 3}}, environments)

	_, err = pool.Exec(ctx, `INSERT INTO environments (name, position) VALUES ('qa', 2)`)
	this.Error(err, "a taken position is refused at commit")
}
