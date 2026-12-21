package bearer

import (
	"encoding/json"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/gofiber/fiber/v3"
)

type tenantSelector struct {
	Tenant json.RawMessage `json:"tenant"`
}

func (this *Keeper) selectTenant(ctx fiber.Ctx, exemption Exemption) error {
	if this.settings.Tenancy != config.TenancyMulti {
		return ctx.Next()
	}

	selector := tenantSelector{}
	if err := json.Unmarshal(ctx.Body(), &selector); err != nil {
		return ctx.Next()
	}

	var tenantID string
	if err := json.Unmarshal(selector.Tenant, &tenantID); err != nil || !tenant.IsID(tenantID) {
		return exemption.NoTenant(ctx)
	}

	bound, err := BindTenant(ctx, this.databases, tenantID)
	if err != nil {
		return RespondUnavailable(ctx, err)
	}

	if !bound {
		return exemption.NoTenant(ctx)
	}

	return ctx.Next()
}
