package health

import (
	"github.com/bidirekt/bidirekt/internal/components"
)

func Register(kernel *components.Components) {
	handler := NewHealthHandler()
	kernel.Server.Get("/livez", handler.Handle)
	kernel.Server.Get("/readyz", NewReadyHandler(kernel.Databases).Handle)
}
