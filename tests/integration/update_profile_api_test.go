package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	updateProfileApiPath        = "/api/update-profile"
	updateProfileApiEmail       = "ugo@x.com"
	updateProfileApiPassword    = "ugo-correct-horse-battery"
	updateProfileApiNewPassword = "ugo-new-correct-horse"
)

func (this *IntegrationSuite) updateProfileApiSignIn() (token, refreshToken string) {
	requestBody, err := json.Marshal(map[string]string{"email": updateProfileApiEmail, "password": updateProfileApiPassword})
	this.Require().NoError(err)

	status, _, body := this.postWithToken("/api/sign-in", "", string(requestBody))
	this.Require().Equal(http.StatusOK, status, body)

	var signedIn struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refreshToken"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &signedIn))

	return signedIn.Token, signedIn.RefreshToken
}

func (this *IntegrationSuite) updateProfileApiBody(currentPassword, newPassword string) string {
	body, err := json.Marshal(map[string]string{"currentPassword": currentPassword, "newPassword": newPassword})
	this.Require().NoError(err)

	return string(body)
}

func (this *IntegrationSuite) TestUpdateProfileApi_ChangesThePasswordKeepingOnlyTheCallersSession() {
	this.createActiveUser(updateProfileApiEmail, model.PermissionWrite, updateProfileApiPassword)
	token, refreshToken := this.updateProfileApiSignIn()
	_, otherRefreshToken := this.updateProfileApiSignIn()
	cookie := this.signInAsUser(updateProfileApiEmail, updateProfileApiPassword)

	status, _, body := this.postWithToken(updateProfileApiPath, token, this.updateProfileApiBody(updateProfileApiPassword, updateProfileApiNewPassword))

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"password changed"}`, body)
	var remaining []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id_hash FROM sessions`).Scan(&remaining))
	this.Equal(tokens.Hash(refreshToken), remaining)
	this.NotEqual(tokens.Hash(otherRefreshToken), remaining)
	this.NotEqual(tokens.Hash(cookie), remaining)
	this.signInToApi(updateProfileApiEmail, updateProfileApiNewPassword)
}

func (this *IntegrationSuite) TestUpdateProfileApi_AnAPIKeyCallerKeepsNoSession() {
	userID := this.createActiveUser(updateProfileApiEmail, model.PermissionWrite, updateProfileApiPassword)
	this.updateProfileApiSignIn()
	random, err := tokens.Random()
	this.Require().NoError(err)
	key := "bdk_" + random
	_, err = this.Pool.Exec(context.Background(),
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission) VALUES ($1, $2, $3, 'ugo-ci', 'write')`,
		userID, tokens.Hash(key), key[:12],
	)
	this.Require().NoError(err)

	status, _, body := this.postWithToken(updateProfileApiPath, key, this.updateProfileApiBody(updateProfileApiPassword, updateProfileApiNewPassword))

	this.Equal(http.StatusOK, status, body)
	this.Equal(0, this.countRows("sessions"))
}

func (this *IntegrationSuite) TestUpdateProfileApi_Refusals() {
	this.createActiveUser(updateProfileApiEmail, model.PermissionWrite, updateProfileApiPassword)
	token, _ := this.updateProfileApiSignIn()

	for name, refused := range map[string]struct{ body, response string }{
		"malformed":       {`{"currentPassword":`, `{"message":"update profile invalid input"}`},
		"missing current": {`{"newPassword":"` + updateProfileApiNewPassword + `"}`, `{"message":"update profile invalid input"}`},
		"wrong current":   {this.updateProfileApiBody("not-the-password", updateProfileApiNewPassword), `{"message":"the current password is wrong"}`},
		"short new":       {this.updateProfileApiBody(updateProfileApiPassword, "short"), `{"message":"the password must have 8 to 128 characters"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(updateProfileApiPath, token, refused.body)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.signInToApi(updateProfileApiEmail, updateProfileApiPassword)
}

func (this *IntegrationSuite) TestUpdateProfileApi_TooManyWrongPasswordsAreRefused() {
	this.createActiveUser(updateProfileApiEmail, model.PermissionWrite, updateProfileApiPassword)
	token, _ := this.updateProfileApiSignIn()
	wrong := this.updateProfileApiBody("not-the-password", updateProfileApiNewPassword)
	for range 10 {
		status, _, _ := this.postWithToken(updateProfileApiPath, token, wrong)
		this.Require().Equal(http.StatusBadRequest, status)
	}

	status, _, body := this.postWithToken(updateProfileApiPath, token, this.updateProfileApiBody(updateProfileApiPassword, updateProfileApiNewPassword))

	this.Equal(http.StatusTooManyRequests, status)
	this.JSONEq(`{"message":"too many attempts, try again later"}`, body)
}

func (this *IntegrationSuite) TestUpdateProfileApi_NeedsAToken() {
	status, _, body := this.postWithToken(updateProfileApiPath, "", this.updateProfileApiBody(updateProfileApiPassword, updateProfileApiNewPassword))

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
