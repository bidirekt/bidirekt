package database

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/bidirekt/bidirekt/migrations"
	"github.com/bidirekt/bidirekt/pkg/migrator"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultDatabaseConnectTimeout = 5 * time.Second
	databaseConnectRetryPause     = 2 * time.Second
)

func Open(url string, attempts int) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("invalid BIDIREKT_DATABASE_URL: %w", err)
	}

	// a ping that gives up does not stop the dial: pgxpool keeps it going in the
	// background, for 2 minutes when the URL sets no connect_timeout
	if poolConfig.ConnConfig.ConnectTimeout == 0 {
		poolConfig.ConnConfig.ConnectTimeout = defaultDatabaseConnectTimeout
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create database pool: %w", err)
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			time.Sleep(databaseConnectRetryPause)
		}

		if err = pingDatabase(pool, poolConfig.ConnConfig.ConnectTimeout); err == nil {
			return pool, nil
		}

		log.Printf("database not ready (attempt %d/%d): %v", attempt, attempts, err)
	}

	pool.Close()

	return nil, fmt.Errorf("database not ready, giving up after attempt %d: %w", attempts, err)
}

func pingDatabase(pool *pgxpool.Pool, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	return pool.Ping(ctx)
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) (applied int, err error) {
	applied, err = migrator.New(pool, migrations.FS, "public.schema_migrations").MigrateContext(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to run migrations: %w", err)
	}

	return applied, nil
}
