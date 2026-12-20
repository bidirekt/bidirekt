package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	editUserApiPath     = "/api/edit-user"
	editUserApiEmail    = "eva@x.com"
	editUserApiPassword = "eva-correct-horse-battery"
	editUserApiUnknown  = "0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"
)

func (this *IntegrationSuite) editUserApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) editUserApiBody(userUUID, email, permission string) string {
	body, err := json.Marshal(map[string]string{"uuid": userUUID, "email": email, "permission": permission})
	this.Require().NoError(err)

	return string(body)
}

func (this *IntegrationSuite) TestEditUserApi_ChangesEmailAndPermissionAndRecordsTheEmailChange() {
	this.createActiveUser(editUserApiEmail, model.PermissionRead, editUserApiPassword)
	userUUID := this.editUserApiUUIDOf(editUserApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken(editUserApiPath, adminToken, this.editUserApiBody(userUUID, "eva.new@x.com", "write"))

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"user edited"}`, body)
	var email, permission string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT email, permission FROM users WHERE uuid = $1`, userUUID).Scan(&email, &permission))
	this.Equal("eva.new@x.com", email)
	this.Equal("write", permission)
	var eventType string
	var encoded []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT type, payload FROM outbox_events`).Scan(&eventType, &encoded))
	this.Equal("user_email_changed", eventType)
	this.JSONEq(`{"userUuid":"`+userUUID+`","email":"eva.new@x.com","previousEmail":"`+editUserApiEmail+`"}`, string(encoded))
}

func (this *IntegrationSuite) TestEditUserApi_RefusesWhatThePageRefuses() {
	this.createActiveUser(editUserApiEmail, model.PermissionRead, editUserApiPassword)
	userUUID := this.editUserApiUUIDOf(editUserApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed uuid":   {this.editUserApiBody("not-a-uuid", "eva.new@x.com", "write"), http.StatusBadRequest, `{"message":"edit user invalid input"}`},
		"uppercase uuid":   {this.editUserApiBody("0B7E5C2A-4F1D-4C8E-9A3B-6D2F1E0C9B8A", "eva.new@x.com", "write"), http.StatusBadRequest, `{"message":"edit user invalid input"}`},
		"missing uuid":     {`{"email":"eva.new@x.com","permission":"write"}`, http.StatusBadRequest, `{"message":"edit user invalid input"}`},
		"malformed body":   {`{"uuid":`, http.StatusBadRequest, `{"message":"edit user invalid input"}`},
		"unknown uuid":     {this.editUserApiBody(editUserApiUnknown, "eva.new@x.com", "write"), http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":        {this.editUserApiBody(this.editUserApiUUIDOf(suiteAdminEmail), "eva.new@x.com", "write"), http.StatusForbidden, `{"message":"forbidden"}`},
		"invalid email":    {this.editUserApiBody(userUUID, "eva", "write"), http.StatusBadRequest, `{"message":"invalid email"}`},
		"ada.@example.com": {this.editUserApiBody(userUUID, "ada.@example.com", "write"), http.StatusBadRequest, `{"message":"invalid email"}`},
		"a..b@example.com": {this.editUserApiBody(userUUID, "a..b@example.com", "write"), http.StatusBadRequest, `{"message":"invalid email"}`},
		"a,b@example.com":  {this.editUserApiBody(userUUID, "a,b@example.com", "write"), http.StatusBadRequest, `{"message":"invalid email"}`},
		"admin permission": {this.editUserApiBody(userUUID, "eva.new@x.com", "admin"), http.StatusBadRequest, `{"message":"invalid permission"}`},
		"email in use":     {this.editUserApiBody(userUUID, suiteWriterEmail, "write"), http.StatusConflict, `{"message":"email already in use"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(editUserApiPath, adminToken, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestEditUserApi_AWriterIsForbidden() {
	this.createActiveUser(editUserApiEmail, model.PermissionRead, editUserApiPassword)

	status, body := this.post(editUserApiPath, this.editUserApiBody(this.editUserApiUUIDOf(editUserApiEmail), "eva.new@x.com", "write"))

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestEditUserApi_NeedsAToken() {
	status, _, body := this.postWithToken(editUserApiPath, "", this.editUserApiBody(editUserApiUnknown, "eva.new@x.com", "write"))

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
