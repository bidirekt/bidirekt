package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
)

const (
	setupAdminApiPath     = "/api/setup"
	setupAdminApiEmail    = "first-admin@x.com"
	setupAdminApiPassword = "first-admin-correct-horse"
)

func (this *IntegrationSuite) TestSetupAdminApi_CreatesTheAdminWhileThereIsNone() {
	this.deleteSuiteAdmin()

	status, _, body := this.postWithToken(setupAdminApiPath, "", `{"email":"`+setupAdminApiEmail+`","password":"`+setupAdminApiPassword+`"}`)
	this.Require().Equal(http.StatusOK, status, body)

	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1 AND permission = 'admin'`, setupAdminApiEmail).Scan(&userUUID))
	this.JSONEq(`{"message":"admin created","user":{"uuid":"`+userUUID+`","email":"`+setupAdminApiEmail+`","permission":"admin","state":"active"}}`, body)
	this.signInToApi(setupAdminApiEmail, setupAdminApiPassword)

	var eventType string
	var encoded []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT type, payload FROM outbox_events`).Scan(&eventType, &encoded))
	this.Equal("user_created", eventType)
	var payload map[string]any
	this.Require().NoError(json.Unmarshal(encoded, &payload))
	this.Equal(map[string]any{"userUuid": userUUID, "email": setupAdminApiEmail, "permission": "admin"}, payload)
}

func (this *IntegrationSuite) TestSetupAdminApi_IsNotFoundOnceAnAdminExists() {
	status, _, body := this.postWithToken(setupAdminApiPath, "", `{"email":"`+setupAdminApiEmail+`","password":"`+setupAdminApiPassword+`"}`)

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"Not Found"}`, body)
	this.Equal(2, this.countRows("users"))
}

func (this *IntegrationSuite) TestSetupAdminApi_InvalidInputCreatesNobody() {
	this.deleteSuiteAdmin()

	for name, invalid := range map[string]struct{ body, response string }{
		"uuid field":       {`{"email":"` + setupAdminApiEmail + `","password":"` + setupAdminApiPassword + `","uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`, `{"message":"setup invalid input"}`},
		"malformed":        {`{"email":`, `{"message":"setup invalid input"}`},
		"invalid email":    {`{"email":"admin","password":"` + setupAdminApiPassword + `"}`, `{"message":"invalid email"}`},
		"ada.@example.com": {`{"email":"ada.@example.com","password":"` + setupAdminApiPassword + `"}`, `{"message":"invalid email"}`},
		"a..b@example.com": {`{"email":"a..b@example.com","password":"` + setupAdminApiPassword + `"}`, `{"message":"invalid email"}`},
		"a,b@example.com":  {`{"email":"a,b@example.com","password":"` + setupAdminApiPassword + `"}`, `{"message":"invalid email"}`},
		"short password":   {`{"email":"` + setupAdminApiEmail + `","password":"short"}`, `{"message":"the password must have 8 to 128 characters"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(setupAdminApiPath, "", invalid.body)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(invalid.response, body)
		})
	}
	this.Equal(1, this.countRows("users"))
}
