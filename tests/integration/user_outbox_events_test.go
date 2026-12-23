package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/gofiber/fiber/v3"
)

const (
	userOutboxEventsEmail    = "ana@x.com"
	userOutboxEventsPassword = "ana-correct-horse"
)

type userOutboxEvent struct {
	Type    string
	Payload map[string]any
}

func (this *IntegrationSuite) userOutboxEvents() []userOutboxEvent {
	rows, err := this.Pool.Query(context.Background(), `SELECT type, payload FROM outbox_events ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()

	events := []userOutboxEvent{}
	for rows.Next() {
		var event userOutboxEvent
		var payload []byte
		this.Require().NoError(rows.Scan(&event.Type, &payload))
		this.Require().NoError(json.Unmarshal(payload, &event.Payload))
		events = append(events, event)
	}
	this.Require().NoError(rows.Err())

	return events
}

func (this *IntegrationSuite) userOutboxEventsUUIDOf(email string) string {
	var userUUID string
	err := this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE lower(email) = lower($1)`, email).Scan(&userUUID)
	this.Require().NoError(err)

	return userUUID
}

func (this *IntegrationSuite) userOutboxEventsPostAsAdmin(path string, form url.Values) (status int) {
	cookie := this.signInAsAdmin()
	_, _, users := this.getPage("/users", cookie)
	status, _, _ = this.postForm(path, cookie, this.csrfTokenFrom(users), form)

	return status
}

func (this *IntegrationSuite) userOutboxEventsCreateActiveUser() (userID int64) {
	userID = this.createActiveUser(userOutboxEventsEmail, model.PermissionWrite, userOutboxEventsPassword)
	this.Require().Empty(this.userOutboxEvents())

	return userID
}

func (this *IntegrationSuite) TestUserOutboxEvents_SetupRecordsUserCreatedWithThePermission() {
	this.deleteSuiteWriter()
	this.deleteSuiteAdmin()
	app, err := internal.Run()
	this.Require().NoError(err)
	this.T().Cleanup(app.Databases.Close)

	form := url.Values{"email": {"first-admin@x.com"}, "password": {"first-admin-correct-horse"}}
	req := httptest.NewRequest("POST", "/setup", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Origin", suitePublicURL)
	resp, err := app.Server.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	this.Require().NoError(err)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	this.Require().Equal(http.StatusSeeOther, resp.StatusCode)

	this.Equal([]userOutboxEvent{{
		Type: "user_created",
		Payload: map[string]any{
			"userUuid":   this.userOutboxEventsUUIDOf("first-admin@x.com"),
			"email":      "first-admin@x.com",
			"permission": "admin",
		},
	}}, this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_InviteRecordsUserInvitedThenTheInviteEmailWithTheLinkID() {
	status := this.userOutboxEventsPostAsAdmin("/users/invite", url.Values{"email": {userOutboxEventsEmail}, "permission": {"read"}})
	this.Require().Equal(http.StatusOK, status)

	var linkID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM one_time_links`).Scan(&linkID))
	userUUID := this.userOutboxEventsUUIDOf(userOutboxEventsEmail)
	this.Equal([]userOutboxEvent{
		{Type: "user_invited", Payload: map[string]any{"userUuid": userUUID, "email": userOutboxEventsEmail}},
		{Type: "invite_email_requested", Payload: map[string]any{"userUuid": userUUID, "email": userOutboxEventsEmail, "linkId": float64(linkID), "kind": "invite"}},
	}, this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_DeactivateAndReactivateRecordOneEventEach() {
	userID := this.userOutboxEventsCreateActiveUser()
	userUUID := this.userOutboxEventsUUIDOf(userOutboxEventsEmail)

	this.Require().Equal(http.StatusSeeOther, this.userOutboxEventsPostAsAdmin(fmt.Sprintf("/users/%d/deactivate", userID), url.Values{}))
	this.Require().Equal(http.StatusSeeOther, this.userOutboxEventsPostAsAdmin(fmt.Sprintf("/users/%d/reactivate", userID), url.Values{}))

	payload := map[string]any{"userUuid": userUUID, "email": userOutboxEventsEmail}
	this.Equal([]userOutboxEvent{
		{Type: "user_deactivated", Payload: payload},
		{Type: "user_reactivated", Payload: payload},
	}, this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_DeactivatingADeactivatedUserRecordsNothingMore() {
	users := repository.NewUserRepository(this.Components.Databases)
	userID := this.userOutboxEventsCreateActiveUser()
	this.Require().True(users.Deactivate(context.Background(), userID))

	this.False(users.Deactivate(context.Background(), userID))
	this.True(users.Reactivate(context.Background(), userID))
	this.False(users.Reactivate(context.Background(), userID))

	events := this.userOutboxEvents()
	this.Require().Len(events, 2)
	this.Equal("user_deactivated", events[0].Type)
	this.Equal("user_reactivated", events[1].Type)
}

func (this *IntegrationSuite) TestUserOutboxEvents_EditWithANewEmailRecordsUserEmailChangedWithThePreviousEmail() {
	userID := this.userOutboxEventsCreateActiveUser()
	userUUID := this.userOutboxEventsUUIDOf(userOutboxEventsEmail)

	status := this.userOutboxEventsPostAsAdmin(fmt.Sprintf("/users/%d/edit", userID), url.Values{"email": {"ana.new@x.com"}, "permission": {"read"}})
	this.Require().Equal(http.StatusSeeOther, status)

	this.Equal([]userOutboxEvent{{
		Type: "user_email_changed",
		Payload: map[string]any{
			"userUuid":      userUUID,
			"email":         "ana.new@x.com",
			"previousEmail": userOutboxEventsEmail,
		},
	}}, this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_EditKeepingTheEmailRecordsNothing() {
	userID := this.userOutboxEventsCreateActiveUser()

	status := this.userOutboxEventsPostAsAdmin(fmt.Sprintf("/users/%d/edit", userID), url.Values{"email": {userOutboxEventsEmail}, "permission": {"read"}})
	this.Require().Equal(http.StatusSeeOther, status)

	this.Empty(this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_EditToAnEmailInUseRollsBackAndRecordsNothing() {
	userID := this.userOutboxEventsCreateActiveUser()

	updated, conflict := repository.NewUserRepository(this.Components.Databases).
		UpdateEmailAndPermission(context.Background(), userID, suiteWriterEmail, model.PermissionRead)

	this.False(updated)
	this.True(conflict)
	this.Empty(this.userOutboxEvents())
}

func (this *IntegrationSuite) TestUserOutboxEvents_InvitingAnEmailInUseRecordsNothing() {
	created := repository.NewUserRepository(this.Components.Databases).CreateInvited(context.Background(),
		&model.User{Email: suiteWriterEmail, Permission: model.PermissionRead},
		&model.OneTimeLink{TokenHash: []byte("writer-invite"), Purpose: model.LinkPurposeInvite, ExpiresAt: time.Now().Add(24 * time.Hour)},
	)

	this.False(created)
	this.Empty(this.userOutboxEvents())
	this.Equal(0, this.countRows("one_time_links"))
}

func (this *IntegrationSuite) TestUserOutboxEvents_AnEventThatFailsRollsBackTheChange() {
	ctx := context.Background()
	_, err := this.Pool.Exec(ctx, `ALTER TABLE outbox_events ADD CONSTRAINT refuse_user_invited CHECK (type <> 'user_invited')`)
	this.Require().NoError(err)
	defer func() {
		_, err := this.Pool.Exec(ctx, `ALTER TABLE outbox_events DROP CONSTRAINT refuse_user_invited`)
		this.Require().NoError(err)
	}()

	this.Panics(func() {
		repository.NewUserRepository(this.Components.Databases).CreateInvited(ctx,
			&model.User{Email: userOutboxEventsEmail, Permission: model.PermissionRead},
			&model.OneTimeLink{TokenHash: []byte("ana-invite"), Purpose: model.LinkPurposeInvite, ExpiresAt: time.Now().Add(24 * time.Hour)},
		)
	})

	_, found := repository.NewUserRepository(this.Components.Databases).FindByEmail(ctx, userOutboxEventsEmail)
	this.False(found)
	this.Equal(0, this.countRows("one_time_links"))
	this.Empty(this.userOutboxEvents())
}
