package integration_test

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	signOutApiPath      = "/api/sign-out"
	signOutApiEmail     = "sol@x.com"
	signOutApiPassword  = "sol-correct-horse-battery"
	signOutApiSignedOut = `{"message":"signed out"}`
)

func (this *IntegrationSuite) signOutApiRefreshToken() string {
	requestBody, err := json.Marshal(map[string]string{"email": signOutApiEmail, "password": signOutApiPassword})
	this.Require().NoError(err)

	status, _, body := this.postWithToken("/api/sign-in", "", string(requestBody))
	this.Require().Equal(http.StatusOK, status, body)

	var signedIn struct {
		RefreshToken string `json:"refreshToken"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &signedIn))

	return signedIn.RefreshToken
}

func (this *IntegrationSuite) signOutApiPost(refreshToken string) (status int, body string) {
	requestBody, err := json.Marshal(map[string]string{"refreshToken": refreshToken})
	this.Require().NoError(err)

	status, _, body = this.postWithToken(signOutApiPath, "", string(requestBody))

	return status, body
}

func (this *IntegrationSuite) TestSignOutApi_RevokesTheRefreshToken() {
	this.createActiveUser(signOutApiEmail, model.PermissionWrite, signOutApiPassword)
	refreshToken := this.signOutApiRefreshToken()
	otherRefreshToken := this.signOutApiRefreshToken()

	status, body := this.signOutApiPost(refreshToken)

	this.Equal(http.StatusOK, status)
	this.JSONEq(signOutApiSignedOut, body)
	status, _, _ = this.postWithToken("/api/refresh-token", "", `{"refreshToken":"`+refreshToken+`"}`)
	this.Equal(http.StatusUnauthorized, status)
	status, _, body = this.postWithToken("/api/refresh-token", "", `{"refreshToken":"`+otherRefreshToken+`"}`)
	this.Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) TestSignOutApi_AnUnknownTokenStillAnswersSignedOut() {
	status, body := this.signOutApiPost("not-a-refresh-token")

	this.Equal(http.StatusOK, status)
	this.JSONEq(signOutApiSignedOut, body)
}

func (this *IntegrationSuite) TestSignOutApi_APageCookieIsNotSignedOut() {
	this.createActiveUser(signOutApiEmail, model.PermissionWrite, signOutApiPassword)
	cookie := this.signInAsUser(signOutApiEmail, signOutApiPassword)

	status, _ := this.signOutApiPost(cookie)

	this.Equal(http.StatusOK, status)
	var count int
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE id_hash = $1`, tokens.Hash(cookie)).Scan(&count))
	this.Equal(1, count)
}

func (this *IntegrationSuite) TestSignOutApi_MissingTokenIsBadRequest() {
	for name, requestBody := range map[string]string{
		"empty object": `{}`,
		"malformed":    `{"refreshToken":`,
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(signOutApiPath, "", requestBody)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"sign out invalid input"}`, body)
		})
	}
}
