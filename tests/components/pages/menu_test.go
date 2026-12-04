package pages_test

import (
	"io"
	"net/http/httptest"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const menuProbeTemplate = "menu_probe.html"

var (
	menuProbeFiles = fstest.MapFS{
		menuProbeTemplate: {Data: []byte(`{{define "title"}}Probe{{end}}{{define "content"}}{{end}}`)},
	}
	menuMarkedItem = regexp.MustCompile(`<a href="[^"]*" aria-current="page">([^<]+)</a>`)
)

func markedMenuItemAt(t *testing.T, path string) string {
	t.Helper()

	app := fiber.New()
	app.Get("/*", func(ctx fiber.Ctx) error {
		access.GrantSession(ctx, access.Session{CSRFToken: "token"})
		access.GrantPrincipal(ctx, access.Principal{UserID: 1, Email: "someone@acme.com", Permission: model.PermissionAdmin})

		return pages.Render(ctx, fiber.StatusOK, menuProbeFiles, menuProbeTemplate, nil)
	})

	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, path, nil))
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	marked := menuMarkedItem.FindAllStringSubmatch(string(body), -1)
	require.Len(t, marked, 1, path)

	return marked[0][1]
}

func TestMenuMarksTheSectionOfThePath(t *testing.T) {
	cases := map[string]string{
		"/":                      "Overview",
		"/activity":              "Activity",
		"/compatibility":         "Compatibility",
		"/checks/7":              "Compatibility",
		"/participants/petstore": "Participants",
		"/environments/3":        "Environments",
		"/users/2/api-keys":      "Users",
		"/profile":               "Profile",
	}
	for path, item := range cases {
		assert.Equal(t, item, markedMenuItemAt(t, path), path)
	}
}
