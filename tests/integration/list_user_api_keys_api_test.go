package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	listUserAPIKeysApiPath     = "/api/list-user-api-keys"
	listUserAPIKeysApiEmail    = "lia@x.com"
	listUserAPIKeysApiPassword = "lia-correct-horse-battery"
)

func (this *IntegrationSuite) listUserAPIKeysApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) listUserAPIKeysApiInsertKey(userID int64, name string, permission model.Permission) {
	_, err := this.Pool.Exec(context.Background(),
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission) VALUES ($1, $2, 'bdk_abcdefgh', $3, $4)`,
		userID, []byte(name), name, permission,
	)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) TestListUserAPIKeysApi_ListsTheUsersKeysWithWhatTheyActAs() {
	userID := this.createActiveUser(listUserAPIKeysApiEmail, model.PermissionWrite, listUserAPIKeysApiPassword)
	this.listUserAPIKeysApiInsertKey(userID, "lia-ci", model.PermissionWrite)
	_, err := this.Pool.Exec(context.Background(), `UPDATE users SET permission = 'read' WHERE id = $1`, userID)
	this.Require().NoError(err)
	userUUID := this.listUserAPIKeysApiUUIDOf(listUserAPIKeysApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.getWithToken(listUserAPIKeysApiPath+"?uuid="+userUUID, adminToken)
	this.Require().Equal(http.StatusOK, status, body)

	var response struct {
		Message string `json:"message"`
		User    struct {
			UUID  string `json:"uuid"`
			Email string `json:"email"`
		} `json:"user"`
		APIKeys []struct {
			ID            int64   `json:"id"`
			Name          string  `json:"name"`
			DisplayPrefix string  `json:"displayPrefix"`
			Permission    string  `json:"permission"`
			ActsAs        string  `json:"actsAs"`
			LastUsedAt    *string `json:"lastUsedAt"`
			ExpiresAt     *string `json:"expiresAt"`
			Expired       bool    `json:"expired"`
		} `json:"apiKeys"`
		Total int `json:"total"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("API keys listed", response.Message)
	this.Equal(userUUID, response.User.UUID)
	this.Equal(listUserAPIKeysApiEmail, response.User.Email)
	this.Equal(1, response.Total)
	this.Require().Len(response.APIKeys, 1)
	key := response.APIKeys[0]
	this.Equal("lia-ci", key.Name)
	this.Equal("bdk_abcdefgh", key.DisplayPrefix)
	this.Equal("write", key.Permission)
	this.Equal("read", key.ActsAs)
	this.Nil(key.LastUsedAt)
	this.Nil(key.ExpiresAt)
	this.False(key.Expired)
}

func (this *IntegrationSuite) TestListUserAPIKeysApi_Refusals() {
	this.createActiveUser(listUserAPIKeysApiEmail, model.PermissionWrite, listUserAPIKeysApiPassword)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		query    string
		status   int
		response string
	}{
		"missing uuid":   {"", http.StatusBadRequest, `{"message":"invalid uuid"}`},
		"malformed uuid": {"?uuid=lia", http.StatusBadRequest, `{"message":"invalid uuid"}`},
		"bad page":       {"?uuid=" + this.listUserAPIKeysApiUUIDOf(listUserAPIKeysApiEmail) + "&page=0", http.StatusBadRequest, `{"message":"invalid page"}`},
		"page past end":  {"?uuid=" + this.listUserAPIKeysApiUUIDOf(listUserAPIKeysApiEmail) + "&page=2", http.StatusNotFound, `{"message":"page not found"}`},
		"unknown uuid":   {"?uuid=0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a", http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":      {"?uuid=" + this.listUserAPIKeysApiUUIDOf(suiteAdminEmail), http.StatusForbidden, `{"message":"forbidden"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.getWithToken(listUserAPIKeysApiPath+refused.query, adminToken)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
}

func (this *IntegrationSuite) TestListUserAPIKeysApi_AWriterIsForbidden() {
	status, body := this.get(listUserAPIKeysApiPath + "?uuid=" + this.listUserAPIKeysApiUUIDOf(suiteWriterEmail))

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestListUserAPIKeysApi_NeedsAToken() {
	status, _, body := this.getWithToken(listUserAPIKeysApiPath+"?uuid=0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a", "")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
