package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/features/show_check"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

const checkSectionsStylesheet = `<link rel="stylesheet" href="/assets/break_report.css">`

const checkSectionsAPIContract = `contract: bidirekt
provides:
  rest:
    /pets/*:
      get:
        responses:
          200: ~
`

const checkSectionsReviewsContract = `contract: bidirekt
provides:
  rest:
    /reviews:
      get:
        responses:
          200: ~
`

const checkSectionsBreakingWebContract = `contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            404: ~
  petstore_reviews:
    rest:
      /reviews:
        get:
          responses:
            200: ~
`

type checkSectionsProbe struct{}

func (this checkSectionsProbe) Protocol() model.Protocol {
	return "probe"
}

func (this checkSectionsProbe) ReportKey() string {
	return "probes"
}

func (this checkSectionsProbe) ToSection(_ breakreport.CheckedCounterpart, tree json.RawMessage) (breakreport.Section, error) {
	var breaks []string
	if tree != nil {
		if err := json.Unmarshal(tree, &breaks); err != nil {
			return breakreport.Section{}, err
		}
	}

	var resources []breakreport.Resource
	for _, broken := range breaks {
		resources = append(resources, breakreport.Resource{
			Title: breakreport.Phrase{breakreport.Code("probe")},
			Lines: []breakreport.Line{{Text: breakreport.Phrase{breakreport.Plain(broken)}, Breaks: []model.ReportBreak{{Reason: "probe_stopped"}}}},
		})
	}
	return breakreport.Section{Resources: resources}, nil
}

func (this *IntegrationSuite) mustPostForCheckSections(path, body string) {
	status, response := this.post(path, body)
	this.Require().Equalf(http.StatusOK, status, "POST %s: %s", path, response)
}

func (this *IntegrationSuite) checkForCheckSections(webContract string) (checkPath string) {
	this.mustPostForCheckSections("/api/environments", `{"environment":"production"}`)
	for _, participant := range []string{"petstore_api", "petstore_reviews", "petstore_web"} {
		this.mustPostForCheckSections("/api/participants", `{"participant":"`+participant+`"}`)
	}
	this.mustPostForCheckSections("/api/contracts", this.publishBody("petstore_api", "1.4.0", contractFragment{"api.yaml", checkSectionsAPIContract}))
	this.mustPostForCheckSections("/api/deployments", `{"participant":"petstore_api","version":"1.4.0","environment":"production"}`)
	this.mustPostForCheckSections("/api/contracts", this.publishBody("petstore_reviews", "1.0.0", contractFragment{"reviews.yaml", checkSectionsReviewsContract}))
	this.mustPostForCheckSections("/api/deployments", `{"participant":"petstore_reviews","version":"1.0.0","environment":"production"}`)
	this.mustPostForCheckSections("/api/contracts", this.publishBody("petstore_web", "2.3.0", contractFragment{"web.yaml", webContract}))
	this.mustPostForCheckSections("/api/can-i-deploy", `{"participant":"petstore_web","version":"2.3.0","environment":"production"}`)

	var checkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT max(id) FROM compatibility_checks`).Scan(&checkID))

	return "/checks/" + strconv.FormatInt(checkID, 10)
}

func (this *IntegrationSuite) storeProbeBreaksForCheckSections(counterpart string, breaks ...string) {
	tree, err := json.Marshal(breaks)
	this.Require().NoError(err)

	_, err = this.Pool.Exec(context.Background(),
		`UPDATE compatibility_checks SET deployable = false, report = jsonb_set(report, ARRAY[$1::text, 'probes'], $2::jsonb)`,
		counterpart, string(tree))
	this.Require().NoError(err)
	_, err = this.Pool.Exec(context.Background(), `UPDATE compatibility_check_results SET deployable = false WHERE counterpart_name = $1`, counterpart)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) getFromProbeCheckPage(path string) string {
	server := fiber.New()
	server.Use(func(ctx fiber.Ctx) error {
		access.GrantSession(ctx, access.Session{CSRFToken: "check-sections-token"})
		access.GrantPrincipal(ctx, access.Principal{UserID: this.adminID, Email: suiteAdminEmail, Permission: model.PermissionRead})
		return ctx.Next()
	})
	show_check.RegisterPages(
		&components.Components{Server: server, Databases: this.Components.Databases},
		breakreport.NewReader([]breakreport.ProtocolSection{checkSectionsProbe{}, restbreakreport.New()}),
		nil,
	)

	resp, err := server.Test(httptest.NewRequest("GET", path, nil), fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)
	this.Require().Equal(http.StatusOK, resp.StatusCode, string(body))

	return string(body)
}

func (this *IntegrationSuite) TestShowCheck_DrawsTheBreaksOfASecondRegisteredSectionLikeTheOthers() {
	checkPath := this.checkForCheckSections(checkSectionsBreakingWebContract)
	this.storeProbeBreaksForCheckSections("petstore_reviews", "petstore_web pings petstore_reviews, but it stopped answering")

	body := this.getFromProbeCheckPage(checkPath)

	this.Equal(2, strings.Count(body, `<details class="cp" open>`))
	this.NotContains(body, `class="cp-row"`)

	reviewsAt := strings.Index(body, `<b class="name">petstore_reviews</b> (1.0.0, deployed)`)
	this.Require().Positive(reviewsAt)
	this.Contains(body[reviewsAt:], `1 break</span></summary>`)
	this.Contains(body[reviewsAt:], `<p class="brk-title"><code>probe</code></p>`)
	this.Contains(body[reviewsAt:], `<span>petstore_web pings petstore_reviews, but it stopped answering</span></p>`)
	this.Contains(body[:reviewsAt], `<p class="brk-ix-name">response 404</p>`)
}

func (this *IntegrationSuite) TestShowCheck_BoostedNavigationFindsTheOneStylesheetInTheSwappedBody() {
	checkPath := this.checkForCheckSections(checkSectionsBreakingWebContract)

	req := httptest.NewRequest("GET", checkPath, nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Boosted", "true")
	status, _, body := this.sendPageRequest(req, this.signInAsAdmin())

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal(1, strings.Count(body, checkSectionsStylesheet))
	this.Less(strings.Index(body, `<main class="main">`), strings.Index(body, checkSectionsStylesheet))
	this.Less(strings.Index(body, checkSectionsStylesheet), strings.Index(body, `<nav class="crumbs"`))
}
