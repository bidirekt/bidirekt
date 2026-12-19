package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	requestPasswordResetApiPath     = "/api/request-password-reset"
	requestPasswordResetApiEmail    = "rosa@x.com"
	requestPasswordResetApiPassword = "rosa-correct-horse-battery"
	requestPasswordResetApiAccepted = `{"message":"if the email has an account, a link is on its way"}`
)

type requestPasswordResetApiLink struct {
	ID        int64
	Purpose   string
	ExpiresAt time.Time
}

func (this *IntegrationSuite) requestPasswordResetApiOpenLinks() []requestPasswordResetApiLink {
	rows, err := this.Pool.Query(context.Background(), `SELECT id, purpose, expires_at FROM one_time_links WHERE used_at IS NULL ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()

	links := []requestPasswordResetApiLink{}
	for rows.Next() {
		var link requestPasswordResetApiLink
		this.Require().NoError(rows.Scan(&link.ID, &link.Purpose, &link.ExpiresAt))
		links = append(links, link)
	}
	this.Require().NoError(rows.Err())

	return links
}

func (this *IntegrationSuite) requestPasswordResetApiEvents() []map[string]any {
	rows, err := this.Pool.Query(context.Background(), `SELECT type, payload FROM outbox_events ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()

	events := []map[string]any{}
	for rows.Next() {
		var eventType string
		var encoded []byte
		this.Require().NoError(rows.Scan(&eventType, &encoded))
		event := map[string]any{}
		this.Require().NoError(json.Unmarshal(encoded, &event))
		event["type"] = eventType
		events = append(events, event)
	}
	this.Require().NoError(rows.Err())

	return events
}

func (this *IntegrationSuite) requestPasswordResetApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) requestPasswordResetApiPost(email string) (status int, body string) {
	status, _, body = this.postWithToken(requestPasswordResetApiPath, "", `{"email":"`+email+`"}`)

	return status, body
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_AnActiveUserGetsAResetLinkAndTheEvent() {
	this.createActiveUser(requestPasswordResetApiEmail, model.PermissionWrite, requestPasswordResetApiPassword)

	status, body := this.requestPasswordResetApiPost("ROSA@x.com")

	this.Equal(http.StatusAccepted, status)
	this.JSONEq(requestPasswordResetApiAccepted, body)
	links := this.requestPasswordResetApiOpenLinks()
	this.Require().Len(links, 1)
	this.Equal("reset", links[0].Purpose)
	this.WithinDuration(time.Now().Add(24*time.Hour), links[0].ExpiresAt, time.Minute)
	this.Equal([]map[string]any{{
		"type":     "password_reset_requested",
		"userUuid": this.requestPasswordResetApiUUIDOf(requestPasswordResetApiEmail),
		"email":    requestPasswordResetApiEmail,
		"linkId":   float64(links[0].ID),
		"purpose":  "reset",
	}}, this.requestPasswordResetApiEvents())
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_AnInvitedUserGetsANewInviteLinkReplacingTheOldOne() {
	userID := this.createActiveUser(requestPasswordResetApiEmail, model.PermissionRead, requestPasswordResetApiPassword)
	this.setUserState(userID, model.UserInvited)
	_, err := this.Pool.Exec(context.Background(),
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ('old-invite', $1, 'invite', now() - interval '1 hour')`, userID,
	)
	this.Require().NoError(err)

	status, body := this.requestPasswordResetApiPost(requestPasswordResetApiEmail)

	this.Equal(http.StatusAccepted, status)
	this.JSONEq(requestPasswordResetApiAccepted, body)
	links := this.requestPasswordResetApiOpenLinks()
	this.Require().Len(links, 1)
	this.Equal("invite", links[0].Purpose)
	this.True(links[0].ExpiresAt.After(time.Now()))
	events := this.requestPasswordResetApiEvents()
	this.Require().Len(events, 1)
	this.Equal("invite", events[0]["purpose"])
	this.Equal(float64(links[0].ID), events[0]["linkId"])
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_AnUnknownOrDeactivatedEmailIsAcceptedAndChangesNothing() {
	deactivatedID := this.createActiveUser(requestPasswordResetApiEmail, model.PermissionWrite, requestPasswordResetApiPassword)
	this.setUserState(deactivatedID, model.UserDeactivated)

	for _, email := range []string{"nobody@x.com", requestPasswordResetApiEmail} {
		this.Run(email, func() {
			status, body := this.requestPasswordResetApiPost(email)

			this.Equal(http.StatusAccepted, status)
			this.JSONEq(requestPasswordResetApiAccepted, body)
		})
	}
	this.Equal(0, this.countRows("one_time_links"))
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_MissingEmailIsBadRequest() {
	for name, requestBody := range map[string]string{"empty object": `{}`, "malformed": `{"email":`} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(requestPasswordResetApiPath, "", requestBody)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"request password reset invalid input"}`, body)
		})
	}
}

func (this *IntegrationSuite) TestRequestPasswordResetApi_ForeignOriginIsForbidden() {
	req := httptest.NewRequest(http.MethodPost, requestPasswordResetApiPath, strings.NewReader(`{"email":"`+requestPasswordResetApiEmail+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")

	status, _, body := this.sendApiRequest(req, "")

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}
