package health

import (
	"github.com/bidirekt/bidirekt/internal/components"
)

func Register(kernel *components.Components) {
	kernel.Server.Get("/livez", NewHealthHandler().Handle)
	kernel.Server.Get("/readyz", NewReadyHandler(kernel.Databases).Handle)
}

func RegisterMultiTenant(kernel *components.Components) {
	kernel.Server.Get("/livez", NewHealthHandler().Handle)
	kernel.Server.Get("/readyz", NewSecretStoreReadyHandler(kernel.SecretStoreReady).Handle)
}
