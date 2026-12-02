package pages

import (
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/guregu/null"
)

func RequestedEnvironmentID(ctx fiber.Ctx, param string) (environmentID null.Int, ok bool) {
	raw := string(ctx.Request().URI().QueryArgs().Peek(param))
	if raw == "" {
		return null.Int{}, true
	}

	id, ok := ParsePositiveInteger(raw)

	return null.IntFrom(id), ok
}

func RequestedTab[T ~string](ctx fiber.Ctx, param string, tabs []T) (tab T, ok bool) {
	query := ctx.Request().URI().QueryArgs()
	if !query.Has(param) {
		return tabs[0], true
	}

	tab = T(query.Peek(param))

	return tab, slices.Contains(tabs, tab)
}
