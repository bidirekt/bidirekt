package bearer

import (
	"slices"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const (
	bearerPrefix           = "Bearer "
	lastUsedResolution     = time.Minute
	unauthenticatedMessage = "unauthenticated"
)

// Exemption is an API path outside the bearer door, with the message its route answers to a body that is not JSON.
type Exemption struct {
	Path         string
	InvalidInput string
}

type Keeper struct {
	settings   config.Settings
	users      *repository.UserRepository
	apiKeys    *repository.APIKeyRepository
	sessions   *repository.SessionRepository
	exemptions []Exemption
}

func NewKeeper(
	settings config.Settings,
	users *repository.UserRepository,
	apiKeys *repository.APIKeyRepository,
	sessions *repository.SessionRepository,
	exemptions []Exemption,
) *Keeper {
	return &Keeper{settings: settings, users: users, apiKeys: apiKeys, sessions: sessions, exemptions: exemptions}
}

func (this *Keeper) Door(ctx fiber.Ctx) error {
	if !pages.IsAPIPath(ctx.Path()) {
		return ctx.Next()
	}

	if index := slices.IndexFunc(this.exemptions, func(exemption Exemption) bool { return exemption.Path == ctx.Path() }); index >= 0 {
		return this.requireJSONFromPublicOrigin(ctx, this.exemptions[index].InvalidInput)
	}

	principal, sessionIDHash, ok := this.toPrincipal(ctx)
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

func (this *Keeper) toPrincipal(ctx fiber.Ctx) (principal access.Principal, sessionIDHash []byte, ok bool) {
	credential, found := strings.CutPrefix(ctx.Get(fiber.HeaderAuthorization), bearerPrefix)
	if !found {
		return access.Principal{}, nil, false
	}

	if strings.HasPrefix(credential, model.APIKeyPrefix) {
		principal, ok = this.apiKeyToPrincipal(ctx, credential)
		return principal, nil, ok
	}

	return this.tokenToPrincipal(ctx, credential)
}

func (this *Keeper) apiKeyToPrincipal(ctx fiber.Ctx, key string) (access.Principal, bool) {
	apiKey, owner, found := this.apiKeys.FindByHash(ctx.Context(), tokens.Hash(key))
	if !found || apiKey.IsExpiredAt(time.Now()) {
		return access.Principal{}, false
	}

	principal, ok := access.PrincipalCappedBy(owner, apiKey.Permission)
	if !ok {
		return access.Principal{}, false
	}

	if !apiKey.LastUsedAt.Valid || time.Since(apiKey.LastUsedAt.Time) > lastUsedResolution {
		this.apiKeys.MarkUsed(ctx.Context(), apiKey.ID)
	}

	return principal, true
}

func (this *Keeper) tokenToPrincipal(ctx fiber.Ctx, token string) (access.Principal, []byte, bool) {
	userID, sessionIDHash, valid := UserIDFrom(this.settings, token)
	if !valid {
		return access.Principal{}, nil, false
	}

	user, found := this.users.FindByID(ctx.Context(), userID)
	if !found {
		return access.Principal{}, nil, false
	}

	principal, active := access.PrincipalOf(user)

	return principal, sessionIDHash, active
}
