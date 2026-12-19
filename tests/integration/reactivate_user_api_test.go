package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	reactivateUserApiPath     = "/api/reactivate-user"
	reactivateUserApiEmail    = "rui@x.com"
	reactivateUserApiPassword = "rui-correct-horse-battery"
)

func (this *IntegrationSuite) reactivateUserApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) TestReactivateUserApi_ReactivatesAndRecordsTheEvent() {
	userID := this.createActiveUser(reactivateUserApiEmail, model.PermissionWrite, reactivateUserApiPassword)
	this.setUserState(userID, model.UserDeactivated)
	userUUID := this.reactivateUserApiUUIDOf(reactivateUserApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken(reactivateUserApiPath, adminToken, `{"uuid":"`+userUUID+`"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"user reactivated"}`, body)
	this.signInToApi(reactivateUserApiEmail, reactivateUserApiPassword)
	var eventType string
	var encoded []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT type, payload FROM outbox_events`).Scan(&eventType, &encoded))
	this.Equal("user_reactivated", eventType)
	this.JSONEq(`{"userUuid":"`+userUUID+`","email":"`+reactivateUserApiEmail+`"}`, string(encoded))
}

func (this *IntegrationSuite) TestReactivateUserApi_Refusals() {
	this.createActiveUser(reactivateUserApiEmail, model.PermissionWrite, reactivateUserApiPassword)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed uuid": {`{"uuid":"rui"}`, http.StatusBadRequest, `{"message":"reactivate user invalid input"}`},
		"uuid as number": {`{"uuid":42}`, http.StatusBadRequest, `{"message":"reactivate user invalid input"}`},
		"unknown uuid":   {`{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`, http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":      {`{"uuid":"` + this.reactivateUserApiUUIDOf(suiteAdminEmail) + `"}`, http.StatusForbidden, `{"message":"forbidden"}`},
		"already active": {`{"uuid":"` + this.reactivateUserApiUUIDOf(reactivateUserApiEmail) + `"}`, http.StatusConflict, `{"message":"user already active"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(reactivateUserApiPath, adminToken, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestReactivateUserApi_AWriterIsForbidden() {
	status, body := this.post(reactivateUserApiPath, `{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestReactivateUserApi_NeedsAToken() {
	status, _, body := this.postWithToken(reactivateUserApiPath, "", `{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
