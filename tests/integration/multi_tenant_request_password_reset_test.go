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
	multiTenantResetPath     = "/api/request-password-reset"
	multiTenantResetEmail    = "rosa@x.com"
	multiTenantResetPassword = "rosa-correct-horse-battery"
	multiTenantResetAccepted = `{"message":"if the email has an account, a link is on its way"}`
)

type multiTenantResetLink struct {
	ID        int64
	Purpose   string
	ExpiresAt time.Time
}

func (this *MultiTenantSuite) multiTenantResetOpenLinks() []multiTenantResetLink {
	rows, err := this.tenantPool(multiTenantAcme).Query(context.Background(), `SELECT id, purpose, expires_at FROM one_time_links WHERE used_at IS NULL ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()

	links := []multiTenantResetLink{}
	for rows.Next() {
		var link multiTenantResetLink
		this.Require().NoError(rows.Scan(&link.ID, &link.Purpose, &link.ExpiresAt))
		links = append(links, link)
	}
	this.Require().NoError(rows.Err())

	return links
}

func (this *MultiTenantSuite) multiTenantResetEvents() []map[string]any {
	rows, err := this.tenantPool(multiTenantAcme).Query(context.Background(), `SELECT type, payload FROM outbox_events ORDER BY id`)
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

func (this *MultiTenantSuite) multiTenantResetUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *MultiTenantSuite) multiTenantResetSetState(userID int64, state model.UserState) {
	query := `UPDATE users SET password_hash = NULL WHERE id = $1`
	if state == model.UserDeactivated {
		query = `UPDATE users SET active = false WHERE id = $1`
	}
	_, err := this.tenantPool(multiTenantAcme).Exec(context.Background(), query, userID)
	this.Require().NoError(err)
}

func (this *MultiTenantSuite) multiTenantResetPost(email string) (status int, body string) {
	status, _, body = this.post(this.Components, multiTenantResetPath, "", `{"tenant":"`+multiTenantAcme+`","email":"`+email+`"}`)

	return status, body
}

func (this *MultiTenantSuite) TestMultiTenantRequestPasswordReset_AnActiveUserGetsAResetLinkAndTheEvent() {
	this.createTenantUser(multiTenantAcme, multiTenantResetEmail, model.PermissionWrite, multiTenantResetPassword)

	status, body := this.multiTenantResetPost("ROSA@x.com")

	this.Equal(http.StatusAccepted, status)
	this.JSONEq(multiTenantResetAccepted, body)
	links := this.multiTenantResetOpenLinks()
	this.Require().Len(links, 1)
	this.Equal("reset", links[0].Purpose)
	this.WithinDuration(time.Now().Add(24*time.Hour), links[0].ExpiresAt, time.Minute)
	this.Equal([]map[string]any{{
		"type":     "password_reset_requested",
		"userUuid": this.multiTenantResetUUIDOf(multiTenantResetEmail),
		"email":    multiTenantResetEmail,
		"linkId":   float64(links[0].ID),
		"purpose":  "reset",
	}}, this.multiTenantResetEvents())
}

func (this *MultiTenantSuite) TestMultiTenantRequestPasswordReset_AnInvitedUserGetsANewInviteLinkReplacingTheOldOne() {
	userID := this.createTenantUser(multiTenantAcme, multiTenantResetEmail, model.PermissionRead, multiTenantResetPassword)
	this.multiTenantResetSetState(userID, model.UserInvited)
	_, err := this.tenantPool(multiTenantAcme).Exec(context.Background(),
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ('old-invite', $1, 'invite', now() - interval '1 hour')`, userID,
	)
	this.Require().NoError(err)

	status, body := this.multiTenantResetPost(multiTenantResetEmail)

	this.Equal(http.StatusAccepted, status)
	this.JSONEq(multiTenantResetAccepted, body)
	links := this.multiTenantResetOpenLinks()
	this.Require().Len(links, 1)
	this.Equal("invite", links[0].Purpose)
	this.True(links[0].ExpiresAt.After(time.Now()))
	events := this.multiTenantResetEvents()
	this.Require().Len(events, 1)
	this.Equal("invite", events[0]["purpose"])
	this.Equal(float64(links[0].ID), events[0]["linkId"])
}

func (this *MultiTenantSuite) TestMultiTenantRequestPasswordReset_AnUnknownOrDeactivatedEmailIsAcceptedAndChangesNothing() {
	deactivatedID := this.createTenantUser(multiTenantAcme, multiTenantResetEmail, model.PermissionWrite, multiTenantResetPassword)
	this.multiTenantResetSetState(deactivatedID, model.UserDeactivated)

	for _, email := range []string{"nobody@x.com", multiTenantResetEmail} {
		this.Run(email, func() {
			status, body := this.multiTenantResetPost(email)

			this.Equal(http.StatusAccepted, status)
			this.JSONEq(multiTenantResetAccepted, body)
		})
	}
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM one_time_links`))
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM outbox_events`))
}

func (this *MultiTenantSuite) TestMultiTenantRequestPasswordReset_MissingEmailIsBadRequest() {
	for name, requestBody := range map[string]string{"no email": `{"tenant":"` + multiTenantAcme + `"}`, "malformed": `{"email":`} {
		this.Run(name, func() {
			status, _, body := this.post(this.Components, multiTenantResetPath, "", requestBody)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"request password reset invalid input"}`, body)
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenantRequestPasswordReset_ForeignOriginIsForbidden() {
	req := httptest.NewRequest(http.MethodPost, multiTenantResetPath, strings.NewReader(`{"tenant":"`+multiTenantAcme+`","email":"`+multiTenantResetEmail+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")

	status, _, body := this.send(this.Components, req, "")

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}
