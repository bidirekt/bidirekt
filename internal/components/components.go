package components

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/accounts"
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
	// AccountsDoor is set in multi-tenant mode only, where accounts tokens open their own routes.
	AccountsDoor *accounts.Door
	// SecretStoreReady is set in multi-tenant mode only, where readiness is the secret store's.
	SecretStoreReady func(ctx context.Context) error
}

func New(
	settings config.Settings,
	sections []breakreport.ProtocolSection,
	apiPathsOutsideBearerDoor []bearer.Exemption,
	apiPathsBehindOwnDoor []bearer.OwnDoor,
) (*Components, error) {
	if settings.Tenancy == config.TenancyMulti {
		return newMultiTenant(settings, apiPathsOutsideBearerDoor, apiPathsBehindOwnDoor)
	}

	return newSingleTenant(settings, sections, apiPathsOutsideBearerDoor, apiPathsBehindOwnDoor)
}

func newSingleTenant(
	settings config.Settings,
	sections []breakreport.ProtocolSection,
	apiPathsOutsideBearerDoor []bearer.Exemption,
	apiPathsBehindOwnDoor []bearer.OwnDoor,
) (*Components, error) {
	pool, err := database.Open(settings.Database.URL, settings.Database.ConnectAttempts)
	if err != nil {
		return nil, err
	}
	databases := database.NewSingle(pool)
	users := repository.NewUserRepository(databases)
	sessionRepository := repository.NewSessionRepository(databases)
	sessionKeeper := sessions.NewKeeper(settings, sessionRepository, users)
	bearerKeeper := bearer.NewKeeper(settings, databases, users, repository.NewAPIKeyRepository(databases), sessionRepository, apiPathsOutsideBearerDoor, apiPathsBehindOwnDoor)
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

func newMultiTenant(settings config.Settings, apiPathsOutsideBearerDoor []bearer.Exemption, apiPathsBehindOwnDoor []bearer.OwnDoor) (*Components, error) {
	databases, err := tenancy.NewOpenBao(settings.MultiTenant.OpenBao, prepareTenantDatabase)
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
		apiPathsBehindOwnDoor,
	)
	accountsDoor := accounts.NewDoor(accounts.NewVerifier(settings.MultiTenant.Accounts, settings.PublicURL, time.Now), databases)

	return &Components{
		Server:           server.NewAPIOnly(settings, bearerKeeper),
		Databases:        databases,
		ListenAddr:       config.ListenAddr(),
		Settings:         settings,
		BearerKeeper:     bearerKeeper,
		AccountsDoor:     accountsDoor,
		SecretStoreReady: databases.Ready,
	}, nil
}

func prepareTenantDatabase(ctx context.Context, tenantID string, pool *pgxpool.Pool) (applied int, err error) {
	applied, err = database.Migrate(ctx, pool)
	if err != nil {
		return 0, err
	}

	databases := database.NewSingle(pool)
	if err := database.CheckTenant(ctx, databases, tenantID); err != nil {
		return 0, err
	}

	return applied, database.DeleteExpiredCredentials(databases)
}
