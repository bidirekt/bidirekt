package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	deactivateUserApiPath     = "/api/deactivate-user"
	deactivateUserApiEmail    = "dan@x.com"
	deactivateUserApiPassword = "dan-correct-horse-battery"
)

func (this *IntegrationSuite) deactivateUserApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) TestDeactivateUserApi_DeactivatesEndsTheTokenAndRecordsTheEvent() {
	this.createActiveUser(deactivateUserApiEmail, model.PermissionWrite, deactivateUserApiPassword)
	userToken := this.signInToApi(deactivateUserApiEmail, deactivateUserApiPassword)
	userUUID := this.deactivateUserApiUUIDOf(deactivateUserApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken(deactivateUserApiPath, adminToken, `{"uuid":"`+userUUID+`"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"user deactivated"}`, body)
	status, _, _ = this.getWithToken("/api/participants", userToken)
	this.Equal(http.StatusUnauthorized, status)
	var eventType string
	var encoded []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT type, payload FROM outbox_events`).Scan(&eventType, &encoded))
	this.Equal("user_deactivated", eventType)
	this.JSONEq(`{"userUuid":"`+userUUID+`","email":"`+deactivateUserApiEmail+`"}`, string(encoded))
}

func (this *IntegrationSuite) TestDeactivateUserApi_Refusals() {
	userID := this.createActiveUser(deactivateUserApiEmail, model.PermissionWrite, deactivateUserApiPassword)
	this.setUserState(userID, model.UserDeactivated)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed uuid":   {`{"uuid":"42"}`, http.StatusBadRequest, `{"message":"deactivate user invalid input"}`},
		"missing uuid":     {`{}`, http.StatusBadRequest, `{"message":"deactivate user invalid input"}`},
		"unknown uuid":     {`{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`, http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":        {`{"uuid":"` + this.deactivateUserApiUUIDOf(suiteAdminEmail) + `"}`, http.StatusForbidden, `{"message":"forbidden"}`},
		"already inactive": {`{"uuid":"` + this.deactivateUserApiUUIDOf(deactivateUserApiEmail) + `"}`, http.StatusConflict, `{"message":"user already deactivated"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(deactivateUserApiPath, adminToken, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestDeactivateUserApi_AWriterIsForbidden() {
	this.createActiveUser(deactivateUserApiEmail, model.PermissionWrite, deactivateUserApiPassword)

	status, body := this.post(deactivateUserApiPath, `{"uuid":"`+this.deactivateUserApiUUIDOf(deactivateUserApiEmail)+`"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestDeactivateUserApi_NeedsAToken() {
	status, _, body := this.postWithToken(deactivateUserApiPath, "", `{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
