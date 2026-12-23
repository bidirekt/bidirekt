package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	inviteUserApiPath  = "/api/invite-user"
	inviteUserApiEmail = "ines@x.com"
)

func (this *IntegrationSuite) inviteUserApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE lower(email) = lower($1)`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) TestInviteUserApi_AdminInvitesAndGetsTheLink() {
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	status, _, body := this.postWithToken(inviteUserApiPath, adminToken, `{"email":"`+inviteUserApiEmail+`","permission":"read"}`)
	this.Require().Equal(http.StatusOK, status, body)

	var response struct {
		Message string `json:"message"`
		User    struct {
			UUID       string `json:"uuid"`
			Email      string `json:"email"`
			Permission string `json:"permission"`
			State      string `json:"state"`
		} `json:"user"`
		Link struct {
			URL       string    `json:"url"`
			ExpiresAt time.Time `json:"expiresAt"`
		} `json:"link"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("user invited", response.Message)
	this.Equal(this.inviteUserApiUUIDOf(inviteUserApiEmail), response.User.UUID)
	this.Equal(inviteUserApiEmail, response.User.Email)
	this.Equal("read", response.User.Permission)
	this.Equal("invited", response.User.State)
	this.WithinDuration(time.Now().Add(24*time.Hour), response.Link.ExpiresAt, time.Minute)

	token, found := strings.CutPrefix(response.Link.URL, suitePublicURL+"/set-password?token=")
	this.Require().True(found, response.Link.URL)
	var linkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM one_time_links WHERE token_hash = $1 AND purpose = 'invite'`, tokens.Hash(token)).Scan(&linkID))

	rows, err := this.Pool.Query(context.Background(), `SELECT type, payload FROM outbox_events ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()
	events := map[string]map[string]any{}
	var types []string
	for rows.Next() {
		var eventType string
		var encoded []byte
		var payload map[string]any
		this.Require().NoError(rows.Scan(&eventType, &encoded))
		this.Require().NoError(json.Unmarshal(encoded, &payload))
		types = append(types, eventType)
		events[eventType] = payload
	}
	this.Require().NoError(rows.Err())
	this.Equal([]string{"user_invited", "invite_email_requested"}, types)
	this.Equal(map[string]any{"userUuid": response.User.UUID, "email": inviteUserApiEmail}, events["user_invited"])
	this.Equal(map[string]any{"userUuid": response.User.UUID, "email": inviteUserApiEmail, "linkId": float64(linkID), "kind": "invite"}, events["invite_email_requested"])
}

func (this *IntegrationSuite) TestInviteUserApi_AnExistingEmailIsAConflictCarryingThatUser() {
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)
	deactivatedID := this.createActiveUser("deactivated@x.com", model.PermissionWrite, "deactivated-correct-horse")
	this.setUserState(deactivatedID, model.UserDeactivated)

	for name, existing := range map[string]struct{ email, permission, state string }{
		"active user":      {suiteWriterEmail, "write", "active"},
		"other case":       {"SUITE-WRITER@x.com", "write", "active"},
		"deactivated user": {"deactivated@x.com", "write", "deactivated"},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(inviteUserApiPath, adminToken, `{"email":"`+existing.email+`","permission":"read"}`)

			this.Equal(http.StatusConflict, status)
			stored := strings.ToLower(existing.email)
			this.JSONEq(`{"message":"email already in use","user":{"uuid":"`+this.inviteUserApiUUIDOf(stored)+`","email":"`+stored+`","permission":"`+existing.permission+`","state":"`+existing.state+`"}}`, body)
		})
	}
	this.Equal(0, this.countRows("one_time_links"))
}

func (this *IntegrationSuite) TestInviteUserApi_InvalidInputIsBadRequestAndInvitesNobody() {
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, invalid := range map[string]struct{ body, response string }{
		"uuid field":         {`{"email":"` + inviteUserApiEmail + `","permission":"read","uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`, `{"message":"invite user invalid input"}`},
		"null uuid field":    {`{"email":"` + inviteUserApiEmail + `","permission":"read","uuid":null}`, `{"message":"invite user invalid input"}`},
		"malformed":          {`{"email":`, `{"message":"invite user invalid input"}`},
		"invalid email":      {`{"email":"ines","permission":"read"}`, `{"message":"invalid email"}`},
		"ada.@example.com":   {`{"email":"ada.@example.com","permission":"read"}`, `{"message":"invalid email"}`},
		"a..b@example.com":   {`{"email":"a..b@example.com","permission":"read"}`, `{"message":"invalid email"}`},
		"a,b@example.com":    {`{"email":"a,b@example.com","permission":"read"}`, `{"message":"invalid email"}`},
		"admin permission":   {`{"email":"` + inviteUserApiEmail + `","permission":"admin"}`, `{"message":"invalid permission"}`},
		"missing permission": {`{"email":"` + inviteUserApiEmail + `"}`, `{"message":"invalid permission"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(inviteUserApiPath, adminToken, invalid.body)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(invalid.response, body)
		})
	}
	this.Equal(2, this.countRows("users"))
}

func (this *IntegrationSuite) TestInviteUserApi_AWriterIsForbidden() {
	status, body := this.post(inviteUserApiPath, `{"email":"`+inviteUserApiEmail+`","permission":"read"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
	this.Equal(2, this.countRows("users"))
}

func (this *IntegrationSuite) TestInviteUserApi_NeedsAToken() {
	status, _, body := this.postWithToken(inviteUserApiPath, "", `{"email":"`+inviteUserApiEmail+`","permission":"read"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
