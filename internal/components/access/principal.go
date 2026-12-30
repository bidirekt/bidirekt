package access

import (
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

const (
	NoAccessMessage  = "you don't have access"
	ForbiddenMessage = "forbidden"
)

type Principal struct {
	UserID     int64
	UserUUID   string
	Email      string
	Permission model.Permission
}

type Session struct {
	IDHash    []byte
	CSRFToken string
	Messages  []model.SessionMessage
}

type principalKey struct{}

type sessionKey struct{}

func PrincipalOf(user *model.User) (Principal, bool) {
	return PrincipalCappedBy(user, user.Permission)
}

func PrincipalCappedBy(user *model.User, ceiling model.Permission) (Principal, bool) {
	if user.State() != model.UserActive {
		return Principal{}, false
	}

	return Principal{UserID: user.ID, UserUUID: user.UUID, Email: user.Email, Permission: user.Permission.CappedBy(ceiling)}, true
}

func (this Principal) IsAdmin() bool {
	return this.Permission == model.PermissionAdmin
}

func (this Principal) CanWrite() bool {
	return this.Permission.Includes(model.PermissionWrite)
}

func GrantPrincipal(ctx fiber.Ctx, principal Principal) {
	ctx.Locals(principalKey{}, principal)
}

func GrantSession(ctx fiber.Ctx, session Session) {
	ctx.Locals(sessionKey{}, session)
}

func PrincipalFrom(ctx fiber.Ctx) (Principal, bool) {
	principal, ok := ctx.Locals(principalKey{}).(Principal)
	return principal, ok
}

func SessionFrom(ctx fiber.Ctx) (Session, bool) {
	session, ok := ctx.Locals(sessionKey{}).(Session)
	return session, ok
}

func IsAdmin(ctx fiber.Ctx) bool {
	principal, ok := PrincipalFrom(ctx)
	return ok && principal.IsAdmin()
}

// IsSignedInAdmin refuses every API key, the admin's own included.
func IsSignedInAdmin(ctx fiber.Ctx) bool {
	_, signedIn := SessionFrom(ctx)

	return signedIn && IsAdmin(ctx)
}

func Allows(ctx fiber.Ctx, permission model.Permission) bool {
	principal, ok := PrincipalFrom(ctx)
	return ok && principal.Permission.Includes(permission)
}
