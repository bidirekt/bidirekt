package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/gofiber/fiber/v3"
)

func (this *IntegrationSuite) livez(method string) (status int, response string) {
	req := httptest.NewRequest(method, "/livez", nil)

	resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()

	bytes, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)

	return resp.StatusCode, string(bytes)
}

func (this *IntegrationSuite) TestHappyPath_LivezReportsStatusAndVersions() {
	status, body := this.livez("GET")
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"status":"ok","brokerVersion":"dev","apiVersion":2}`, body)
}

func (this *IntegrationSuite) TestUnhappyPath_PostLivezIsNotRouted() {
	status, body := this.livez("POST")
	this.Equal(http.StatusMethodNotAllowed, status)
	this.JSONEq(`{"message":"Method Not Allowed"}`, body)
}

func (this *IntegrationSuite) TestUnhappyPath_LivezIsRoutedOnlyAtItsExactPath() {
	cookie := this.signInAsAdmin()

	for _, path := range []string{"/LIVEZ", "/livez/"} {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: "bidirekt_session", Value: cookie})

		resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
		this.Require().NoError(err)
		_ = resp.Body.Close()

		this.Equal(http.StatusNotFound, resp.StatusCode, path)
	}
}
