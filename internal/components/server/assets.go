package server

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
)

//go:embed assets
var assetFiles embed.FS

func serveAssets(server *fiber.App) {
	server.Get("/assets/"+breakreport.Stylesheet, static.New(breakreport.Stylesheet, static.Config{FS: breakreport.PageFiles}))
	server.Use("/assets", static.New("assets", static.Config{FS: assetFiles}))
}
