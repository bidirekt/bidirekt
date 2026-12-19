package components

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/bidirekt/bidirekt/internal/components/server"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/components/tenancy"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Databases interface {
	repository.Databases
	Close()
}

type Components struct {
	Server        *fiber.App
	Databases     Databases
	ListenAddr    string
	Settings      config.Settings
	SessionKeeper *sessions.Keeper
	BearerKeeper  *bearer.Keeper
	// SecretStoreReady is set in multi-tenant mode only, where readiness is the secret store's.
	SecretStoreReady func(ctx context.Context) error
}

func New(settings config.Settings, sections []breakreport.ProtocolSection, apiPathsOutsideBearerDoor []bearer.Exemption) (*Components, error) {
	if settings.Tenancy == config.TenancyMulti {
		return newMultiTenant(settings, apiPathsOutsideBearerDoor)
	}

	return newSingleTenant(settings, sections, apiPathsOutsideBearerDoor)
}

func newSingleTenant(settings config.Settings, sections []breakreport.ProtocolSection, apiPathsOutsideBearerDoor []bearer.Exemption) (*Components, error) {
	pool, err := database.Open(settings.Database.URL, settings.Database.ConnectAttempts)
	if err != nil {
		return nil, err
	}
	databases := database.NewSingle(pool)
	users := repository.NewUserRepository(databases)
	sessionRepository := repository.NewSessionRepository(databases)
	sessionKeeper := sessions.NewKeeper(settings, sessionRepository, users)
	bearerKeeper := bearer.NewKeeper(settings, databases, users, repository.NewAPIKeyRepository(databases), sessionRepository, apiPathsOutsideBearerDoor)
	httpServer := server.New(settings, sessionKeeper, bearerKeeper, sections)

	if _, err := database.Migrate(context.Background(), pool); err != nil {
		pool.Close()
		return nil, err
	}

	if err := database.DeleteExpiredCredentials(databases); err != nil {
		pool.Close()
		return nil, err
	}

	return &Components{
		Server:        httpServer,
		Databases:     databases,
		ListenAddr:    config.ListenAddr(),
		Settings:      settings,
		SessionKeeper: sessionKeeper,
		BearerKeeper:  bearerKeeper,
	}, nil
}

func newMultiTenant(settings config.Settings, apiPathsOutsideBearerDoor []bearer.Exemption) (*Components, error) {
	databases, err := tenancy.NewOpenBao(settings.OpenBao, migrateAndDeleteExpiredCredentials)
	if err != nil {
		return nil, err
	}
	bearerKeeper := bearer.NewKeeper(
		settings,
		databases,
		repository.NewUserRepository(databases),
		repository.NewAPIKeyRepository(databases),
		repository.NewSessionRepository(databases),
		apiPathsOutsideBearerDoor,
	)

	return &Components{
		Server:           server.NewAPIOnly(settings, bearerKeeper),
		Databases:        databases,
		ListenAddr:       config.ListenAddr(),
		Settings:         settings,
		BearerKeeper:     bearerKeeper,
		SecretStoreReady: databases.Ready,
	}, nil
}

func migrateAndDeleteExpiredCredentials(ctx context.Context, pool *pgxpool.Pool) (applied int, err error) {
	applied, err = database.Migrate(ctx, pool)
	if err != nil {
		return 0, err
	}

	return applied, database.DeleteExpiredCredentials(database.NewSingle(pool))
}
