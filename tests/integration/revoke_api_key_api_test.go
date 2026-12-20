package integration_test

import (
	"context"
	"net/http"
	"strconv"
)

const revokeAPIKeyApiPath = "/api/revoke-api-key"

func (this *IntegrationSuite) revokeAPIKeyApiInsertKey(userID int64, name string) (keyID int64) {
	err := this.Pool.QueryRow(context.Background(),
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission) VALUES ($1, $2, 'bdk_abcdefgh', $3, 'read') RETURNING id`,
		userID, []byte(name), name,
	).Scan(&keyID)
	this.Require().NoError(err)

	return keyID
}

func (this *IntegrationSuite) revokeAPIKeyApiWriterID() (userID int64) {
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, suiteWriterEmail).Scan(&userID))

	return userID
}

func (this *IntegrationSuite) TestRevokeAPIKeyApi_RevokesTheCallersOwnKey() {
	keyID := this.revokeAPIKeyApiInsertKey(this.revokeAPIKeyApiWriterID(), "writer-ci")

	status, body := this.post(revokeAPIKeyApiPath, `{"id":`+strconv.FormatInt(keyID, 10)+`}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"API key revoked"}`, body)
	this.Equal(0, this.countRows("api_keys"))
}

func (this *IntegrationSuite) TestRevokeAPIKeyApi_Refusals() {
	adminKeyID := this.revokeAPIKeyApiInsertKey(this.adminID, "admin-ci")

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed":          {`{"id":`, http.StatusBadRequest, `{"message":"revoke API key invalid input"}`},
		"id as text":         {`{"id":"1"}`, http.StatusBadRequest, `{"message":"revoke API key invalid input"}`},
		"missing id":         {`{}`, http.StatusBadRequest, `{"message":"revoke API key invalid input"}`},
		"another user's key": {`{"id":` + strconv.FormatInt(adminKeyID, 10) + `}`, http.StatusNotFound, `{"message":"API key not found"}`},
		"unknown key":        {`{"id":999999}`, http.StatusNotFound, `{"message":"API key not found"}`},
	} {
		this.Run(name, func() {
			status, body := this.post(revokeAPIKeyApiPath, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(1, this.countRows("api_keys"))
}

func (this *IntegrationSuite) TestRevokeAPIKeyApi_NeedsAToken() {
	status, _, body := this.postWithToken(revokeAPIKeyApiPath, "", `{"id":1}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
