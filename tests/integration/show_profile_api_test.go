package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showProfileApiPath     = "/api/show-profile"
	showProfileApiEmail    = "sofia@x.com"
	showProfileApiPassword = "sofia-correct-horse-battery"
)

func (this *IntegrationSuite) showProfileApiInsertKey(userID int64, name string) {
	_, err := this.Pool.Exec(context.Background(),
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission) VALUES ($1, $2, 'bdk_abcdefgh', $3, 'read')`,
		userID, []byte(name), name,
	)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) TestShowProfileApi_ShowsTheCallerAndOnlyTheirKeys() {
	userID := this.createActiveUser(showProfileApiEmail, model.PermissionRead, showProfileApiPassword)
	this.showProfileApiInsertKey(userID, "sofia-ci")
	this.showProfileApiInsertKey(this.adminID, "admin-ci")
	token := this.signInToApi(showProfileApiEmail, showProfileApiPassword)

	status, _, body := this.getWithToken(showProfileApiPath, token)
	this.Require().Equal(http.StatusOK, status, body)

	var response struct {
		Message string `json:"message"`
		User    struct {
			UUID       string `json:"uuid"`
			Email      string `json:"email"`
			Permission string `json:"permission"`
		} `json:"user"`
		APIKeys []struct {
			Name       string `json:"name"`
			Permission string `json:"permission"`
			ActsAs     string `json:"actsAs"`
		} `json:"apiKeys"`
		Page      int64 `json:"page"`
		PageCount int64 `json:"pageCount"`
		Total     int   `json:"total"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE id = $1`, userID).Scan(&userUUID))
	this.Equal("profile shown", response.Message)
	this.Equal(userUUID, response.User.UUID)
	this.Equal(showProfileApiEmail, response.User.Email)
	this.Equal("read", response.User.Permission)
	this.Equal(int64(1), response.Page)
	this.Equal(int64(1), response.PageCount)
	this.Equal(1, response.Total)
	this.Require().Len(response.APIKeys, 1)
	this.Equal("sofia-ci", response.APIKeys[0].Name)
	this.Equal("read", response.APIKeys[0].ActsAs)
}

func (this *IntegrationSuite) TestShowProfileApi_BadOrMissingPage() {
	status, body := this.get(showProfileApiPath + "?page=-1")
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"invalid page"}`, body)

	status, body = this.get(showProfileApiPath + "?page=2")
	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"page not found"}`, body)
}

func (this *IntegrationSuite) TestShowProfileApi_NeedsAToken() {
	status, _, body := this.getWithToken(showProfileApiPath, "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
