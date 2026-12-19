package bearer

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const (
	bearerPrefix           = "Bearer "
	lastUsedResolution     = time.Minute
	unauthenticatedMessage = "unauthenticated"
	unavailableMessage     = "service unavailable"
)

// Exemption is an API path outside the bearer door, with the message its route answers to a body that is not JSON;
// in multi-tenant mode its body names the tenant, and NoTenant answers when that tenant has no database.
type Exemption struct {
	Path         string
	InvalidInput string
	NoTenant     fiber.Handler
}

type Keeper struct {
	settings   config.Settings
	databases  repository.Databases
	users      *repository.UserRepository
	apiKeys    *repository.APIKeyRepository
	sessions   *repository.SessionRepository
	exemptions []Exemption
}

func NewKeeper(
	settings config.Settings,
	databases repository.Databases,
	users *repository.UserRepository,
	apiKeys *repository.APIKeyRepository,
	sessions *repository.SessionRepository,
	exemptions []Exemption,
) *Keeper {
	return &Keeper{settings: settings, databases: databases, users: users, apiKeys: apiKeys, sessions: sessions, exemptions: exemptions}
}

func (this *Keeper) Door(ctx fiber.Ctx) error {
	if !pages.IsAPIPath(ctx.Path()) {
		return ctx.Next()
	}

	if exemption, found := this.exemptionOf(ctx.Path()); found {
		return this.requireJSONFromPublicOrigin(ctx, exemption.InvalidInput, func() error { return this.selectTenant(ctx, exemption) })
	}

	principal, sessionIDHash, ok, err := this.toPrincipal(ctx)
	if err != nil {
		return respondUnavailable(ctx, err)
	}

	if !ok {
		ctx.Set(fiber.HeaderWWWAuthenticate, "Bearer")
		return respond.Problem(ctx, fiber.StatusUnauthorized, unauthenticatedMessage)
	}

	access.GrantPrincipal(ctx, principal)
	if sessionIDHash != nil {
		access.GrantSession(ctx, access.Session{IDHash: sessionIDHash})
	}

	return ctx.Next()
}

func (this *Keeper) exemptionOf(path string) (Exemption, bool) {
	for _, exemption := range this.exemptions {
		if exemption.Path == path {
			return exemption, true
		}
	}

	return Exemption{}, false
}

func (this *Keeper) toPrincipal(ctx fiber.Ctx) (principal access.Principal, sessionIDHash []byte, ok bool, err error) {
	credential, found := strings.CutPrefix(ctx.Get(fiber.HeaderAuthorization), bearerPrefix)
	if !found {
		return access.Principal{}, nil, false, nil
	}

	if model.IsAPIKey(credential) {
		principal, ok, err = this.apiKeyToPrincipal(ctx, credential)
		return principal, nil, ok, err
	}

	return this.tokenToPrincipal(ctx, credential)
}

func (this *Keeper) apiKeyToPrincipal(ctx fiber.Ctx, key string) (access.Principal, bool, error) {
	tenantID, ok := this.apiKeyTenant(key)
	if !ok {
		return access.Principal{}, false, nil
	}

	if bound, err := this.bindTenant(ctx, tenantID); !bound || err != nil {
		return access.Principal{}, false, err
	}

	apiKey, owner, found := this.apiKeys.FindByHash(ctx.Context(), tokens.Hash(key))
	if !found || apiKey.IsExpiredAt(time.Now()) {
		return access.Principal{}, false, nil
	}

	principal, ok := access.PrincipalCappedBy(owner, apiKey.Permission)
	if !ok {
		return access.Principal{}, false, nil
	}

	if !apiKey.LastUsedAt.Valid || time.Since(apiKey.LastUsedAt.Time) > lastUsedResolution {
		this.apiKeys.MarkUsed(ctx.Context(), apiKey.ID)
	}

	return principal, true, nil
}

func (this *Keeper) apiKeyTenant(key string) (tenantID string, ok bool) {
	if this.settings.Tenancy != config.TenancyMulti {
		return "", true
	}

	return model.APIKeyTenant(key)
}

func (this *Keeper) tokenToPrincipal(ctx fiber.Ctx, token string) (access.Principal, []byte, bool, error) {
	tenantID, userID, sessionIDHash, valid := UserIDFrom(this.settings, token)
	if !valid {
		return access.Principal{}, nil, false, nil
	}

	if bound, err := this.bindTenant(ctx, tenantID); !bound || err != nil {
		return access.Principal{}, nil, false, err
	}

	user, found := this.users.FindByID(ctx.Context(), userID)
	if !found {
		return access.Principal{}, nil, false, nil
	}

	principal, active := access.PrincipalOf(user)

	return principal, sessionIDHash, active, nil
}

func (this *Keeper) bindTenant(ctx fiber.Ctx, tenantID string) (bound bool, err error) {
	if tenantID == "" {
		return true, nil
	}

	requestCtx := tenant.With(ctx.Context(), tenantID)
	pool, err := this.databases.Pool(requestCtx)
	if errors.Is(err, tenant.ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	ctx.SetContext(tenant.WithPool(requestCtx, pool))

	return true, nil
}

func respondUnavailable(ctx fiber.Ctx, err error) error {
	log.Printf("request %s %s failed: %v", ctx.Method(), ctx.Path(), err)

	return respond.Problem(ctx, fiber.StatusServiceUnavailable, unavailableMessage)
}
