package components

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/bidirekt/bidirekt/internal/components/server"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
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
}

func New(sections []breakreport.ProtocolSection, apiPathsOutsideBearerDoor []bearer.Exemption) (*Components, error) {
	settings, err := config.Read()
	if err != nil {
		return nil, err
	}

	pool, err := database.Open(settings.Database.URL, settings.Database.ConnectAttempts)
	if err != nil {
		return nil, err
	}
	databases := database.NewSingle(pool)
	users := repository.NewUserRepository(databases)
	sessionRepository := repository.NewSessionRepository(databases)
	sessionKeeper := sessions.NewKeeper(settings, sessionRepository, users)
	bearerKeeper := bearer.NewKeeper(settings, users, repository.NewAPIKeyRepository(databases), sessionRepository, apiPathsOutsideBearerDoor)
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
