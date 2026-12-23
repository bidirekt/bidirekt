package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

const (
	setupTenantEmail      = "owner@acme.com"
	setupTenantOtherEmail = "other@acme.com"
	setupTenantNew        = "8a7b6c5d-4e3f-4a2b-9c1d-0e9f8a7b6c5d"
)

type setupTenantResponse struct {
	Message string `json:"message"`
	User    struct {
		UUID       string `json:"uuid"`
		Email      string `json:"email"`
		Permission string `json:"permission"`
		State      string `json:"state"`
	} `json:"user"`
}

func (this *MultiTenantSuite) setupTenant(tenantID, email string) (status int, body string) {
	status, _, body = this.post(this.Components, "/api/setup-tenant", this.accountsToken(tenantID, "setup-tenant"), fmt.Sprintf(`{"email":%q}`, email))
	return status, body
}

func (this *MultiTenantSuite) setupTenantEvents(tenantID string) (events []map[string]any) {
	rows, err := this.tenantPool(tenantID).Query(context.Background(), `SELECT jsonb_build_object('type', type, 'payload', payload) FROM outbox_events ORDER BY id`)
	this.Require().NoError(err)
	defer rows.Close()

	for rows.Next() {
		var event map[string]any
		this.Require().NoError(rows.Scan(&event))
		events = append(events, event)
	}
	this.Require().NoError(rows.Err())

	return events
}

func (this *MultiTenantSuite) setupTenantRecorded(tenantID string) (recorded []string) {
	rows, err := this.tenantPool(tenantID).Query(context.Background(), `SELECT uuid::text FROM tenant`)
	this.Require().NoError(err)
	defer rows.Close()

	for rows.Next() {
		var uuid string
		this.Require().NoError(rows.Scan(&uuid))
		recorded = append(recorded, uuid)
	}
	this.Require().NoError(rows.Err())

	return recorded
}

func (this *MultiTenantSuite) TestSetupTenant_CreatesTheAdminWithoutAPasswordAndAnAccountReadyInvite() {
	status, body := this.setupTenant(multiTenantAcme, setupTenantEmail)

	this.Require().Equal(http.StatusCreated, status, body)
	var response setupTenantResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &response))
	this.Equal("admin created", response.Message)
	this.Equal(setupTenantEmail, response.User.Email)
	this.Equal("admin", response.User.Permission)
	this.Equal("invited", response.User.State)

	var userUUID string
	var hasPassword bool
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`SELECT uuid::text, password_hash IS NOT NULL FROM users WHERE email = $1 AND permission = 'admin'`, setupTenantEmail,
	).Scan(&userUUID, &hasPassword))
	this.Equal(response.User.UUID, userUUID)
	this.False(hasPassword)

	var linkID int64
	var purpose string
	var expiresAt time.Time
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`SELECT l.id, l.purpose, l.expires_at FROM one_time_links l JOIN users u ON u.id = l.user_id WHERE u.uuid = $1`, userUUID,
	).Scan(&linkID, &purpose, &expiresAt))
	this.Equal("invite", purpose)
	this.WithinDuration(time.Now().Add(24*time.Hour), expiresAt, time.Minute)

	this.Equal([]map[string]any{
		{"type": "user_created", "payload": map[string]any{"userUuid": userUUID, "email": setupTenantEmail, "permission": "admin"}},
		{"type": "invite_email_requested", "payload": map[string]any{"userUuid": userUUID, "email": setupTenantEmail, "linkId": float64(linkID), "kind": "account_ready"}},
	}, this.setupTenantEvents(multiTenantAcme))
	this.Equal([]string{multiTenantAcme}, this.setupTenantRecorded(multiTenantAcme))
}

func (this *MultiTenantSuite) TestSetupTenant_HoldsOnlyTheAccountReadyEmailForTwoMinutes() {
	status, body := this.setupTenant(multiTenantAcme, setupTenantEmail)
	this.Require().Equal(http.StatusCreated, status, body)

	this.Equal(1, this.countTenantRows(multiTenantAcme,
		`SELECT count(*) FROM outbox_events WHERE type = 'invite_email_requested' AND next_attempt_at = created_at + interval '2 minutes'`))
	this.Equal(1, this.countTenantRows(multiTenantAcme,
		`SELECT count(*) FROM outbox_events WHERE type = 'user_created' AND next_attempt_at IS NULL`))
}

func (this *MultiTenantSuite) TestSetupTenant_SameEmailAgainChangesNothing() {
	status, body := this.setupTenant(multiTenantAcme, setupTenantEmail)
	this.Require().Equal(http.StatusCreated, status, body)
	var created setupTenantResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &created))
	var before string
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`SELECT (SELECT json_agg(users)::text FROM users) || (SELECT json_agg(one_time_links)::text FROM one_time_links)`,
	).Scan(&before))

	status, body = this.setupTenant(multiTenantAcme, setupTenantEmail)

	this.Require().Equal(http.StatusOK, status, body)
	var again setupTenantResponse
	this.Require().NoError(json.Unmarshal([]byte(body), &again))
	this.Equal("admin already created", again.Message)
	this.Equal(created.User, again.User)
	var after string
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`SELECT (SELECT json_agg(users)::text FROM users) || (SELECT json_agg(one_time_links)::text FROM one_time_links)`,
	).Scan(&after))
	this.Equal(before, after)
	this.Len(this.setupTenantEvents(multiTenantAcme), 2)
}

func (this *MultiTenantSuite) TestSetupTenant_AnotherAdminIsAConflict() {
	status, body := this.setupTenant(multiTenantAcme, setupTenantEmail)
	this.Require().Equal(http.StatusCreated, status, body)

	status, body = this.setupTenant(multiTenantAcme, setupTenantOtherEmail)

	this.Equal(http.StatusConflict, status, body)
	this.JSONEq(`{"message":"another admin already exists"}`, body)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM users`))
	this.Len(this.setupTenantEvents(multiTenantAcme), 2)
}

func (this *MultiTenantSuite) TestSetupTenant_EmailOfAnotherUserIsAConflict() {
	this.createTenantUser(multiTenantAcme, setupTenantEmail, "write", multiTenantWriterPassword)

	status, body := this.setupTenant(multiTenantAcme, setupTenantEmail)

	this.Equal(http.StatusConflict, status, body)
	this.JSONEq(`{"message":"email already in use"}`, body)
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Empty(this.setupTenantRecorded(multiTenantAcme))
}

func (this *MultiTenantSuite) TestSetupTenant_InvalidEmailIsABadRequest() {
	for _, body := range []string{`{"email":"not-an-email"}`, `{}`} {
		this.Run(body, func() {
			status, _, response := this.post(this.Components, "/api/setup-tenant", this.accountsToken(multiTenantAcme, "setup-tenant"), body)

			this.Equal(http.StatusBadRequest, status, response)
			this.JSONEq(`{"message":"invalid email"}`, response)
		})
	}
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM users`))
}

func (this *MultiTenantSuite) TestSetupTenant_ABodyThatIsNotJSONIsABadRequest() {
	req := this.setupTenantRequest(`email=owner@acme.com`)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	status, _, body := this.send(this.Components, req, this.accountsToken(multiTenantAcme, "setup-tenant"))

	this.Equal(http.StatusBadRequest, status, body)
	this.JSONEq(`{"message":"setup tenant invalid input"}`, body)
}

func (this *MultiTenantSuite) TestSetupTenant_MigratesABrandNewDatabaseBeforeWriting() {
	this.createTenantDatabase(setupTenantNew)
	this.Require().False(this.tableExists(setupTenantNew, "users"))

	status, body := this.setupTenant(setupTenantNew, setupTenantEmail)

	this.Require().Equal(http.StatusCreated, status, body)
	this.Equal(1, this.countTenantRows(setupTenantNew, `SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Equal([]string{setupTenantNew}, this.setupTenantRecorded(setupTenantNew))
}

func (this *MultiTenantSuite) TestSetupTenant_ConcurrentRequestsWithDifferentEmailsCreateOneAdmin() {
	var waiting sync.WaitGroup
	statuses := make([]int, 2)
	for index, email := range []string{setupTenantEmail, setupTenantOtherEmail} {
		waiting.Go(func() { statuses[index], _ = this.setupTenant(multiTenantAcme, email) })
	}
	waiting.Wait()

	this.ElementsMatch([]int{http.StatusCreated, http.StatusConflict}, statuses)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Len(this.setupTenantEvents(multiTenantAcme), 2)
}

func (this *MultiTenantSuite) setupTenantRequest(body string) *http.Request {
	return httptest.NewRequest("POST", "/api/setup-tenant", strings.NewReader(body))
}
