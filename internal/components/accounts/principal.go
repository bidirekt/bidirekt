package accounts

import "github.com/gofiber/fiber/v3"

type Purpose string

const (
	PurposeSetupTenant     Purpose = "setup-tenant"
	PurposeIssueLink       Purpose = "issue-link"
	PurposeInitialPassword Purpose = "initial-password"
)

type Principal struct {
	Tenant  string
	Purpose Purpose
	Email   string
}

type principalKey struct{}

func grantPrincipal(ctx fiber.Ctx, principal Principal) {
	ctx.Locals(principalKey{}, principal)
}

func PrincipalFrom(ctx fiber.Ctx) Principal {
	principal, _ := ctx.Locals(principalKey{}).(Principal)
	return principal
}
