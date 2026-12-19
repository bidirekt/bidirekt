package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
)

const (
	setPasswordApiPath     = "/api/set-password"
	setPasswordApiEmail    = "sara@x.com"
	setPasswordApiToken    = "sara-invite-token"
	setPasswordApiPassword = "sara-correct-horse-battery"
)

func (this *IntegrationSuite) setPasswordApiInvite(expiresAt time.Time) {
	var userID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`INSERT INTO users (email, permission) VALUES ($1, 'read') RETURNING id`, setPasswordApiEmail,
	).Scan(&userID))
	_, err := this.Pool.Exec(context.Background(),
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, 'invite', $3)`,
		tokens.Hash(setPasswordApiToken), userID, expiresAt,
	)
	this.Require().NoError(err)
}

func (this *IntegrationSuite) TestSetPasswordApi_SetsThePasswordAndAnswersTheEmail() {
	this.setPasswordApiInvite(time.Now().Add(time.Hour))

	status, _, body := this.postWithToken(setPasswordApiPath, "", `{"token":"`+setPasswordApiToken+`","password":"`+setPasswordApiPassword+`"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"password set","email":"`+setPasswordApiEmail+`"}`, body)
	this.signInToApi(setPasswordApiEmail, setPasswordApiPassword)
}

func (this *IntegrationSuite) TestSetPasswordApi_AUsedOrExpiredLinkIsGone() {
	for name, expiresAt := range map[string]time.Time{"expired": time.Now().Add(-time.Minute), "used": time.Now().Add(time.Hour)} {
		this.Run(name, func() {
			_, err := this.Pool.Exec(context.Background(), `DELETE FROM one_time_links; DELETE FROM users WHERE email = '`+setPasswordApiEmail+`'`)
			this.Require().NoError(err)
			this.setPasswordApiInvite(expiresAt)
			if name == "used" {
				status, _, body := this.postWithToken(setPasswordApiPath, "", `{"token":"`+setPasswordApiToken+`","password":"`+setPasswordApiPassword+`"}`)
				this.Require().Equal(http.StatusOK, status, body)
			}

			status, _, body := this.postWithToken(setPasswordApiPath, "", `{"token":"`+setPasswordApiToken+`","password":"another-correct-horse"}`)

			this.Equal(http.StatusGone, status)
			this.JSONEq(`{"message":"this link is no longer valid, ask your admin for a new one"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestSetPasswordApi_InvalidInput() {
	this.setPasswordApiInvite(time.Now().Add(time.Hour))

	for name, invalid := range map[string]struct{ body, response string }{
		"missing token":  {`{"password":"` + setPasswordApiPassword + `"}`, `{"message":"set password invalid input"}`},
		"malformed":      {`{"token":`, `{"message":"set password invalid input"}`},
		"short password": {`{"token":"` + setPasswordApiToken + `","password":"short"}`, `{"message":"the password must have 8 to 128 characters"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(setPasswordApiPath, "", invalid.body)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(invalid.response, body)
		})
	}
	var hasPassword bool
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT password_hash IS NOT NULL FROM users WHERE email = $1`, setPasswordApiEmail).Scan(&hasPassword))
	this.False(hasPassword)
}

func (this *IntegrationSuite) TestSetPasswordApi_ForeignOriginIsForbidden() {
	this.setPasswordApiInvite(time.Now().Add(time.Hour))
	req := httptest.NewRequest(http.MethodPost, setPasswordApiPath, strings.NewReader(`{"token":"`+setPasswordApiToken+`","password":"`+setPasswordApiPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")

	status, _, body := this.sendApiRequest(req, "")

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}
