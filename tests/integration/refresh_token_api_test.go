package integration_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/golang-jwt/jwt/v5"
)

const (
	refreshTokenApiPath     = "/api/refresh-token"
	refreshTokenApiEmail    = "rita@x.com"
	refreshTokenApiPassword = "rita-correct-horse-battery"
	refreshTokenApiInvalid  = `{"message":"invalid refresh token"}`
)

type refreshTokenApiSignedIn struct {
	Message      string `json:"message"`
	Token        string `json:"token"`
	ExpiresAt    string `json:"expiresAt"`
	RefreshToken string `json:"refreshToken"`
}

func (this *IntegrationSuite) refreshTokenApiSignIn() (userID int64, signedIn refreshTokenApiSignedIn) {
	userID = this.createActiveUser(refreshTokenApiEmail, model.PermissionWrite, refreshTokenApiPassword)
	requestBody, err := json.Marshal(map[string]string{"email": refreshTokenApiEmail, "password": refreshTokenApiPassword})
	this.Require().NoError(err)

	status, _, body := this.postWithToken("/api/sign-in", "", string(requestBody))
	this.Require().Equal(http.StatusOK, status, body)
	this.Require().NoError(json.Unmarshal([]byte(body), &signedIn))
	this.Require().NotEmpty(signedIn.RefreshToken)

	return userID, signedIn
}

func (this *IntegrationSuite) refreshTokenApiRefresh(refreshToken string) (status int, body string) {
	requestBody, err := json.Marshal(map[string]string{"refreshToken": refreshToken})
	this.Require().NoError(err)

	status, _, body = this.postWithToken(refreshTokenApiPath, "", string(requestBody))

	return status, body
}

func (this *IntegrationSuite) refreshTokenApiSID(token string) string {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return this.Components.Settings.TokenSigningKey, nil },
		jwt.WithValidMethods([]string{"HS256"}),
	)
	this.Require().NoError(err)

	sid, _ := claims["sid"].(string)

	return sid
}

func (this *IntegrationSuite) TestRefreshTokenApi_SignInStoresTheRefreshTokenHashedAndTheTokenCarriesItsSession() {
	_, signedIn := this.refreshTokenApiSignIn()

	var kind string
	err := this.Pool.QueryRow(context.Background(), `SELECT kind FROM sessions WHERE id_hash = $1`, tokens.Hash(signedIn.RefreshToken)).Scan(&kind)
	this.Require().NoError(err)
	this.Equal("refresh", kind)
	this.Equal(hex.EncodeToString(tokens.Hash(signedIn.RefreshToken)), this.refreshTokenApiSID(signedIn.Token))
}

func (this *IntegrationSuite) TestRefreshTokenApi_GivesANewTokenForTheSameSession() {
	_, signedIn := this.refreshTokenApiSignIn()

	status, body := this.refreshTokenApiRefresh(signedIn.RefreshToken)
	this.Require().Equal(http.StatusOK, status, body)

	var refreshed struct {
		Message   string `json:"message"`
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &refreshed))
	this.Equal("token refreshed", refreshed.Message)
	this.Equal(this.refreshTokenApiSID(signedIn.Token), this.refreshTokenApiSID(refreshed.Token))
	expiresAt, err := time.Parse(time.RFC3339, refreshed.ExpiresAt)
	this.Require().NoError(err)
	this.WithinDuration(time.Now().Add(15*time.Minute), expiresAt, 5*time.Second)

	status, _, body = this.getWithToken("/api/participants", refreshed.Token)
	this.Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) TestRefreshTokenApi_RefreshingMarksTheSessionSeen() {
	_, signedIn := this.refreshTokenApiSignIn()
	idHash := tokens.Hash(signedIn.RefreshToken)
	_, err := this.Pool.Exec(context.Background(), `UPDATE sessions SET last_seen_at = now() - interval '7 hours' WHERE id_hash = $1`, idHash)
	this.Require().NoError(err)

	status, body := this.refreshTokenApiRefresh(signedIn.RefreshToken)
	this.Require().Equal(http.StatusOK, status, body)

	var lastSeenAt time.Time
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT last_seen_at FROM sessions WHERE id_hash = $1`, idHash).Scan(&lastSeenAt))
	this.WithinDuration(time.Now(), lastSeenAt, time.Minute)
}

func (this *IntegrationSuite) TestRefreshTokenApi_RefusesAnIdleOrTooOldSessionAndEndsIt() {
	for name, update := range map[string]string{
		"idle eight hours": `UPDATE sessions SET last_seen_at = now() - interval '8 hours 1 minute' WHERE id_hash = $1`,
		"seven days old":   `UPDATE sessions SET created_at = now() - interval '7 days 1 minute' WHERE id_hash = $1`,
	} {
		this.Run(name, func() {
			_, err := this.Pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, refreshTokenApiEmail)
			this.Require().NoError(err)
			_, signedIn := this.refreshTokenApiSignIn()
			idHash := tokens.Hash(signedIn.RefreshToken)
			_, err = this.Pool.Exec(context.Background(), update, idHash)
			this.Require().NoError(err)

			status, body := this.refreshTokenApiRefresh(signedIn.RefreshToken)

			this.Equal(http.StatusUnauthorized, status)
			this.JSONEq(refreshTokenApiInvalid, body)
			var count int
			this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE id_hash = $1`, idHash).Scan(&count))
			this.Equal(0, count)
		})
	}
}

func (this *IntegrationSuite) TestRefreshTokenApi_RefusesTheRefreshTokenOfADeactivatedUser() {
	userID, signedIn := this.refreshTokenApiSignIn()
	this.setUserState(userID, model.UserDeactivated)

	status, body := this.refreshTokenApiRefresh(signedIn.RefreshToken)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(refreshTokenApiInvalid, body)
}

func (this *IntegrationSuite) TestRefreshTokenApi_RefusesAnUnknownToken() {
	status, body := this.refreshTokenApiRefresh("not-a-refresh-token")

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(refreshTokenApiInvalid, body)
}

func (this *IntegrationSuite) TestRefreshTokenApi_APageCookieNeverRefreshes() {
	this.createActiveUser(refreshTokenApiEmail, model.PermissionWrite, refreshTokenApiPassword)
	cookie := this.signInAsUser(refreshTokenApiEmail, refreshTokenApiPassword)

	status, body := this.refreshTokenApiRefresh(cookie)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(refreshTokenApiInvalid, body)
}

func (this *IntegrationSuite) TestRefreshTokenApi_ARefreshTokenNeverOpensAPage() {
	_, signedIn := this.refreshTokenApiSignIn()

	status, header, _ := this.getPage("/profile", signedIn.RefreshToken)

	this.Equal(http.StatusSeeOther, status)
	this.Contains(header.Get("Location"), "/sign-in")
}

func (this *IntegrationSuite) TestRefreshTokenApi_MissingOrMalformedBodyIsBadRequest() {
	for name, requestBody := range map[string]string{
		"empty object":  `{}`,
		"empty token":   `{"refreshToken":""}`,
		"malformed":     `{"refreshToken":`,
		"token as text": `{"refreshToken":42}`,
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(refreshTokenApiPath, "", requestBody)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"refresh token invalid input"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestRefreshTokenApi_ForeignOriginIsForbidden() {
	_, signedIn := this.refreshTokenApiSignIn()
	req := httptest.NewRequest(http.MethodPost, refreshTokenApiPath, strings.NewReader(`{"refreshToken":"`+signedIn.RefreshToken+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")

	status, _, body := this.sendApiRequest(req, "")

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}
