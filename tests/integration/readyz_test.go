package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/gofiber/fiber/v3"
)

func (this *IntegrationSuite) readyz(server *fiber.App, method string) (status int, response string) {
	req := httptest.NewRequest(method, "/readyz", nil)

	resp, err := server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()

	bytes, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)

	return resp.StatusCode, string(bytes)
}

func (this *IntegrationSuite) TestHappyPath_ReadyzAnswersOkWhileTheDatabaseIsUp() {
	status, body := this.readyz(this.Components.Server, "GET")
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"status":"ok"}`, body)
}

func (this *IntegrationSuite) TestUnhappyPath_ReadyzAnswersUnavailableWhenTheDatabaseIsUnreachable() {
	app, err := internal.Run()
	this.Require().NoError(err)
	app.Databases.Close()

	status, body := this.readyz(app.Server, "GET")
	this.Equal(http.StatusServiceUnavailable, status)
	this.JSONEq(`{"message":"database unavailable"}`, body)
}

func (this *IntegrationSuite) TestUnhappyPath_PostReadyzIsNotRouted() {
	status, body := this.readyz(this.Components.Server, "POST")
	this.Equal(http.StatusMethodNotAllowed, status)
	this.JSONEq(`{"message":"Method Not Allowed"}`, body)
}

func (this *IntegrationSuite) TestUnhappyPath_ReadyzIsRoutedOnlyAtItsExactPath() {
	cookie := this.signInAsAdmin()

	for _, path := range []string{"/READYZ", "/readyz/"} {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: "bidirekt_session", Value: cookie})

		resp, err := this.Components.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
		this.Require().NoError(err)
		_ = resp.Body.Close()

		this.Equal(http.StatusNotFound, resp.StatusCode, path)
	}
}
