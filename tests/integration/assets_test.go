package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

func (this *IntegrationSuite) fetchAsset(path string) (status int, contentType string, body string) {
	req := httptest.NewRequest("GET", path, nil)

	resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()

	bytes, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)

	return resp.StatusCode, resp.Header.Get("Content-Type"), string(bytes)
}

func (this *IntegrationSuite) TestHappyPath_HtmxIsServedAsJavaScript() {
	status, contentType, body := this.fetchAsset("/assets/htmx.min.js")
	this.Equal(http.StatusOK, status)
	this.Contains(contentType, "javascript")
	this.Contains(body, "htmx")
}

func (this *IntegrationSuite) TestHappyPath_HtmxLicenseIsServed() {
	status, _, body := this.fetchAsset("/assets/htmx.LICENSE")
	this.Equal(http.StatusOK, status)
	this.Contains(body, "Zero-Clause BSD")
}

func (this *IntegrationSuite) TestHappyPath_AppScriptConfiguresHtmx() {
	status, contentType, body := this.fetchAsset("/assets/app.js")
	this.Equal(http.StatusOK, status)
	this.Contains(contentType, "javascript")
	this.Contains(body, "htmx.config.includeIndicatorStyles = false")
	this.Contains(body, "htmx.config.historyCacheSize = 0")
	this.Contains(body, "htmx.config.responseHandling")
	this.Contains(body, `form.hasAttribute("data-submit-on-change")`)
	this.Contains(body, "form.requestSubmit()")
}

func (this *IntegrationSuite) TestHappyPath_StylesheetIsServedAsCSS() {
	status, contentType, _ := this.fetchAsset("/assets/bundle.css")
	this.Equal(http.StatusOK, status)
	this.Contains(contentType, "text/css")
}

func (this *IntegrationSuite) TestHappyPath_FaviconIsServedAsSVG() {
	status, contentType, body := this.fetchAsset("/assets/favicon.svg")
	this.Equal(http.StatusOK, status)
	this.Contains(contentType, "image/svg+xml")
	this.Contains(body, "🤝")
}

func (this *IntegrationSuite) TestHappyPath_SignedOutPagesLinkTheFavicon() {
	_, _, body := this.fetchAsset("/sign-in")
	this.Contains(body, `<link rel="icon" href="/assets/favicon.svg" type="image/svg+xml">`)
}

func (this *IntegrationSuite) TestHappyPath_SignedInPagesLinkTheFavicon() {
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "bidirekt_session", Value: this.signInAsAdmin()})

	resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)

	this.Equal(http.StatusOK, resp.StatusCode)
	this.Contains(string(body), `<link rel="icon" href="/assets/favicon.svg" type="image/svg+xml">`)
}

func (this *IntegrationSuite) TestUnhappyPath_AssetsAreServedOnlyAtTheirExactPath() {
	req := httptest.NewRequest("GET", "/ASSETS/bundle.css", nil)
	req.AddCookie(&http.Cookie{Name: "bidirekt_session", Value: this.signInAsAdmin()})

	resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	_ = resp.Body.Close()

	this.Equal(http.StatusNotFound, resp.StatusCode)
}

func (this *IntegrationSuite) TestHappyPath_TheBreakReportHasOneStylesheetServedAsCSS() {
	status, contentType, body := this.fetchAsset("/assets/break_report.css")
	this.Equal(http.StatusOK, status)
	this.Contains(contentType, "text/css")
	this.Contains(body, ".brk-title{")
	this.Contains(body, ".fixes{")

	_, _, shared := this.fetchAsset("/assets/bundle.css")
	for _, rule := range strings.Split(body, "\n") {
		if selector, _, isRule := strings.Cut(rule, "{"); isRule {
			this.NotContains(shared, "\n"+selector+"{")
		}
	}
}

func (this *IntegrationSuite) TestUnhappyPath_OnlyTheStylesheetOfTheBreakReportIsServedFromItsFiles() {
	for _, path := range []string{"/assets/break_report.html", "/assets/protocols/endpoints.css", "/assets/protocols/operations.css"} {
		status, _, _ := this.fetchAsset(path)
		this.Equal(http.StatusNotFound, status, path)
	}
}
