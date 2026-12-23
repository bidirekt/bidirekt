package server

import (
	"errors"
	"log"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/input"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/components/versions"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// contracts of a few thousand resources do not fit fiber's 4 MiB default
const publishBodyLimit = 8 * 1024 * 1024

const internalErrorMessage = "internal error"

const somethingWentWrongMessage = "something went wrong"

const pageContentSecurityPolicy = "default-src 'self'; frame-ancestors 'none'"

func respondError(ctx fiber.Ctx, err error) error {
	log.Printf("request %s %s failed: %v", ctx.Method(), ctx.Path(), err)

	ctx.Response().Header.Del(fiber.HeaderLocation)
	ctx.Response().Header.Del("HX-Redirect")

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return respond.Problem(ctx, fiberErr.Code, fiberErr.Message)
	}

	message := internalErrorMessage
	if respond.PageRequested(ctx) {
		message = somethingWentWrongMessage
	}
	return respond.Problem(ctx, fiber.StatusInternalServerError, message)
}

func New(settings config.Settings, sessionKeeper *sessions.Keeper, bearerKeeper *bearer.Keeper, sections []breakreport.ProtocolSection) *fiber.App {
	server := newApp(settings)
	server.Use(helmet.New(helmet.Config{
		Next:                  func(ctx fiber.Ctx) bool { return !pages.IsPagePath(ctx.Path()) },
		ContentSecurityPolicy: pageContentSecurityPolicy,
	}))
	server.Use(input.Door())
	serveAssets(server, sections)
	server.Use(versions.Door)
	server.Use(sessionKeeper.Door)
	server.Use(bearerKeeper.Door)

	return server
}

func NewAPIOnly(settings config.Settings, bearerKeeper *bearer.Keeper) *fiber.App {
	server := newApp(settings)
	server.Use(input.Door())
	server.Use(versions.Door)
	server.Use(bearerKeeper.Door)

	return server
}

func newApp(settings config.Settings) *fiber.App {
	appConfig := fiber.Config{
		BodyLimit:     publishBodyLimit,
		ErrorHandler:  respondError,
		CaseSensitive: true,
		StrictRouting: true,
	}
	if len(settings.TrustedProxies) > 0 {
		appConfig.TrustProxy = true
		appConfig.TrustProxyConfig = fiber.TrustProxyConfig{Proxies: settings.TrustedProxies}
		appConfig.ProxyHeader = fiber.HeaderXForwardedFor
		appConfig.EnableIPValidation = true
	}
	server := fiber.New(appConfig)
	server.Server().SecureErrorLogMessage = true

	server.Use(recover.New(recover.Config{EnableStackTrace: true}))

	return server
}
