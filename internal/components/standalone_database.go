package components

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func OpenDatabase() (Databases, error) {
	settings, err := config.ReadDatabase()
	if err != nil {
		return nil, err
	}

	pool, err := database.Open(settings.URL, settings.ConnectAttempts)
	if err != nil {
		return nil, err
	}

	return database.NewSingle(pool), nil
}

func Migrate(ctx context.Context, databases repository.Databases) (applied int, err error) {
	pool, err := databases.Pool(ctx)
	if err != nil {
		return 0, err
	}

	return database.Migrate(ctx, pool)
}
