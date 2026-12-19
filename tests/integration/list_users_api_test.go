package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const listUsersApiPath = "/api/list-users"

type listUsersApiResponse struct {
	Message string `json:"message"`
	Users   []struct {
		UUID       string `json:"uuid"`
		Email      string `json:"email"`
		Permission string `json:"permission"`
		State      string `json:"state"`
		CreatedAt  string `json:"createdAt"`
	} `json:"users"`
	Page      int64 `json:"page"`
	PageCount int64 `json:"pageCount"`
	Total     int   `json:"total"`
}

func (this *IntegrationSuite) TestListUsersApi_ListsEveryUserByEmailWithTheirState() {
	invitedID := this.createActiveUser("ivo@x.com", model.PermissionRead, "ivo-correct-horse")
	this.setUserState(invitedID, model.UserInvited)
	deactivatedID := this.createActiveUser("dora@x.com", model.PermissionWrite, "dora-correct-horse")
	this.setUserState(deactivatedID, model.UserDeactivated)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken(listUsersApiPath, adminToken)
	this.Require().Equal(http.StatusOK, status, body)

	var response listUsersApiResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("users listed", response.Message)
	this.Equal(int64(1), response.Page)
	this.Equal(int64(1), response.PageCount)
	this.Equal(4, response.Total)
	rows := []string{}
	for _, user := range response.Users {
		var storedUUID string
		this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, user.Email).Scan(&storedUUID))
		this.Equal(storedUUID, user.UUID)
		this.NotEmpty(user.CreatedAt)
		rows = append(rows, user.Email+" "+user.Permission+" "+user.State)
	}
	this.Equal([]string{
		"admin@example.com admin active",
		"dora@x.com write deactivated",
		"ivo@x.com read invited",
		"suite-writer@x.com write active",
	}, rows)
}

func (this *IntegrationSuite) TestListUsersApi_PagesTwentyFiveUsersAtATime() {
	for index := range 25 {
		this.createActiveUser(fmt.Sprintf("user-%02d@x.com", index), model.PermissionRead, "list-users-correct-horse")
	}
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken(listUsersApiPath+"?page=2", adminToken)
	this.Require().Equal(http.StatusOK, status, body)

	var response listUsersApiResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal(int64(2), response.Page)
	this.Equal(int64(2), response.PageCount)
	this.Equal(27, response.Total)
	this.Len(response.Users, 2)
}

func (this *IntegrationSuite) TestListUsersApi_BadOrMissingPage() {
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken(listUsersApiPath+"?page=zero", adminToken)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"invalid page"}`, body)

	status, _, body = this.getWithToken(listUsersApiPath+"?page=2", adminToken)
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"page not found"}`, body)
}

func (this *IntegrationSuite) TestListUsersApi_AWriterIsForbidden() {
	status, body := this.get(listUsersApiPath)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestListUsersApi_NeedsAToken() {
	status, _, body := this.getWithToken(listUsersApiPath, "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
