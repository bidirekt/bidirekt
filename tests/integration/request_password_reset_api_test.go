package integration_test

import (
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	requestPasswordResetApiPath     = "/api/request-password-reset"
	requestPasswordResetApiEmail    = "rosa@x.com"
	requestPasswordResetApiPassword = "rosa-correct-horse-battery"
)

func (this *IntegrationSuite) TestRequestPasswordResetApi_IsNotOutsideTheBearerDoorInSingleTenantMode() {
	this.createActiveUser(requestPasswordResetApiEmail, model.PermissionWrite, requestPasswordResetApiPassword)

	status, _, body := this.postWithToken(requestPasswordResetApiPath, "", `{"email":"`+requestPasswordResetApiEmail+`"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
	this.Equal(0, this.countRows("one_time_links"))
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_IsNotARouteInSingleTenantMode() {
	this.createActiveUser(requestPasswordResetApiEmail, model.PermissionWrite, requestPasswordResetApiPassword)

	status, body := this.post(requestPasswordResetApiPath, `{"email":"`+requestPasswordResetApiEmail+`"}`)

	this.Equal(http.StatusNotFound, status, body)
	this.Equal(0, this.countRows("one_time_links"))
	this.Equal(0, this.countRows("outbox_events"))
}
