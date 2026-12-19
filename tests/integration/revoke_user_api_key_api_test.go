package integration_test

import (
	"context"
	"net/http"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	revokeUserAPIKeyApiPath     = "/api/revoke-user-api-key"
	revokeUserAPIKeyApiEmail    = "ravi@x.com"
	revokeUserAPIKeyApiPassword = "ravi-correct-horse-battery"
)

func (this *IntegrationSuite) revokeUserAPIKeyApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) revokeUserAPIKeyApiInsertKey(userID int64, name string) (keyID int64) {
	err := this.Pool.QueryRow(context.Background(),
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission) VALUES ($1, $2, 'bdk_abcdefgh', $3, 'read') RETURNING id`,
		userID, []byte(name), name,
	).Scan(&keyID)
	this.Require().NoError(err)

	return keyID
}

func (this *IntegrationSuite) revokeUserAPIKeyApiBody(userUUID string, keyID int64) string {
	return `{"uuid":"` + userUUID + `","keyId":` + strconv.FormatInt(keyID, 10) + `}`
}

func (this *IntegrationSuite) TestRevokeUserAPIKeyApi_RevokesTheKey() {
	userID := this.createActiveUser(revokeUserAPIKeyApiEmail, model.PermissionWrite, revokeUserAPIKeyApiPassword)
	keyID := this.revokeUserAPIKeyApiInsertKey(userID, "ravi-ci")
	keptID := this.revokeUserAPIKeyApiInsertKey(userID, "ravi-laptop")
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken(revokeUserAPIKeyApiPath, adminToken, this.revokeUserAPIKeyApiBody(this.revokeUserAPIKeyApiUUIDOf(revokeUserAPIKeyApiEmail), keyID))

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"API key revoked"}`, body)
	var remaining int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM api_keys`).Scan(&remaining))
	this.Equal(keptID, remaining)
}

func (this *IntegrationSuite) TestRevokeUserAPIKeyApi_Refusals() {
	userID := this.createActiveUser(revokeUserAPIKeyApiEmail, model.PermissionWrite, revokeUserAPIKeyApiPassword)
	keyID := this.revokeUserAPIKeyApiInsertKey(userID, "ravi-ci")
	writerKeyID := this.revokeUserAPIKeyApiInsertKey(this.revokeUserAPIKeyApiWriterID(), "writer-ci")
	userUUID := this.revokeUserAPIKeyApiUUIDOf(revokeUserAPIKeyApiEmail)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed uuid":     {this.revokeUserAPIKeyApiBody("ravi", keyID), http.StatusBadRequest, `{"message":"revoke user API key invalid input"}`},
		"missing key":        {`{"uuid":"` + userUUID + `"}`, http.StatusBadRequest, `{"message":"revoke user API key invalid input"}`},
		"unknown uuid":       {this.revokeUserAPIKeyApiBody("0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a", keyID), http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":          {this.revokeUserAPIKeyApiBody(this.revokeUserAPIKeyApiUUIDOf(suiteAdminEmail), keyID), http.StatusForbidden, `{"message":"forbidden"}`},
		"another user's key": {this.revokeUserAPIKeyApiBody(userUUID, writerKeyID), http.StatusNotFound, `{"message":"API key not found"}`},
		"unknown key":        {this.revokeUserAPIKeyApiBody(userUUID, 999999), http.StatusNotFound, `{"message":"API key not found"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(revokeUserAPIKeyApiPath, adminToken, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(2, this.countRows("api_keys"))
}

func (this *IntegrationSuite) revokeUserAPIKeyApiWriterID() (userID int64) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, suiteWriterEmail).Scan(&userID))

	return userID
}

func (this *IntegrationSuite) TestRevokeUserAPIKeyApi_AWriterIsForbidden() {
	status, body := this.post(revokeUserAPIKeyApiPath, this.revokeUserAPIKeyApiBody("0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a", 1))

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestRevokeUserAPIKeyApi_NeedsAToken() {
	status, _, body := this.postWithToken(revokeUserAPIKeyApiPath, "", this.revokeUserAPIKeyApiBody("0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a", 1))

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
