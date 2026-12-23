package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
)

const multiTenantInvalidCredentials = `{"message":"invalid credentials"}`

func (this *MultiTenantSuite) TestMultiTenant_SignInChecksThePasswordInTheChosenTenantAndCarriesItInTheToken() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)

	status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))

	this.Require().Equal(http.StatusOK, status, body)
	var signedIn struct {
		Message      string `json:"message"`
		Token        string `json:"token"`
		ExpiresAt    string `json:"expiresAt"`
		RefreshToken string `json:"refreshToken"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &signedIn))
	this.Equal("signed in", signedIn.Message)
	this.NotEmpty(signedIn.ExpiresAt)
	this.NotEmpty(signedIn.RefreshToken)
	this.Equal(multiTenantAcme, this.tokenClaims(signedIn.Token)["tenant"])
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM sessions WHERE kind = 'refresh'`))
	this.Equal(0, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM sessions`))
}

func (this *MultiTenantSuite) TestMultiTenant_SignInRefusesEveryWrongSelectorWithTheWrongPasswordAnswer() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", "globex-writer-correct-horse")

	for name, body := range map[string]string{
		"wrong password":          this.signInBody(multiTenantAcme, multiTenantWriterEmail, "not-the-password"),
		"unknown email":           this.signInBody(multiTenantAcme, "nobody@example.com", multiTenantWriterPassword),
		"another tenant password": this.signInBody(multiTenantGlobex, multiTenantWriterEmail, multiTenantWriterPassword),
		"tenant without database": this.signInBody(multiTenantWithoutDatabase, multiTenantWriterEmail, multiTenantWriterPassword),
		"non-UUID tenant":         this.signInBody("acme", multiTenantWriterEmail, multiTenantWriterPassword),
		"missing tenant":          `{"email":"` + multiTenantWriterEmail + `","password":"` + multiTenantWriterPassword + `"}`,
		"numeric tenant":          `{"tenant":42,"email":"` + multiTenantWriterEmail + `","password":"` + multiTenantWriterPassword + `"}`,
	} {
		this.Run(name, func() {
			status, _, response := this.post(this.Components, "/api/sign-in", "", body)

			this.Equal(http.StatusUnauthorized, status)
			this.JSONEq(multiTenantInvalidCredentials, response)
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_KeepsEachTenantInItsOwnDatabase() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", "globex-writer-correct-horse")
	acme := this.signIn(multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword).Token
	globex := this.signIn(multiTenantGlobex, multiTenantWriterEmail, "globex-writer-correct-horse").Token

	status, _, body := this.post(this.Components, "/api/participants", acme, `{"participant":"billing"}`)
	this.Require().Equal(http.StatusOK, status, body)

	this.Equal([]string{"billing"}, this.participantsOf(acme))
	this.Empty(this.participantsOf(globex))
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM participants`))
	this.Equal(0, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM participants`))
}

func (this *MultiTenantSuite) participantsOf(credential string) []string {
	status, _, body := this.get(this.Components, "/api/participants", credential)
	this.Require().Equal(http.StatusOK, status, body)

	var listed struct {
		Participants []string `json:"participants"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &listed))

	return listed.Participants
}

func (this *MultiTenantSuite) TestMultiTenant_RefusesTokensWithoutAUsableTenant() {
	userID := this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	sessionIDHash := tokens.Hash("multi-tenant-session")
	singleTenantSettings := this.Components.Settings
	singleTenantSettings.Tenancy = "single"

	withoutTenant, _, err := bearer.Issue(singleTenantSettings, "", userID, sessionIDHash, time.Now())
	this.Require().NoError(err)
	withoutDatabase, _, err := bearer.Issue(this.Components.Settings, multiTenantWithoutDatabase, userID, sessionIDHash, time.Now())
	this.Require().NoError(err)
	withNonUUIDTenant, _, err := bearer.Issue(this.Components.Settings, "acme", userID, sessionIDHash, time.Now())
	this.Require().NoError(err)

	for name, token := range map[string]string{"without tenant": withoutTenant, "tenant without database": withoutDatabase, "non-UUID tenant": withNonUUIDTenant} {
		this.Run(name, func() {
			status, _, body := this.get(this.Components, "/api/participants", token)

			this.Equal(http.StatusUnauthorized, status)
			this.JSONEq(`{"message":"unauthenticated"}`, body)
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_RefreshesAndSignsOutWithTheTenantAsSelector() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	refreshToken := this.signIn(multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword).RefreshToken

	status, _, body := this.post(this.Components, "/api/refresh-token", "", `{"tenant":"`+multiTenantAcme+`","refreshToken":"`+refreshToken+`"}`)
	this.Require().Equal(http.StatusOK, status, body)
	token := this.jsonField(body, "token")
	this.Equal(multiTenantAcme, this.tokenClaims(token)["tenant"])
	status, _, _ = this.get(this.Components, "/api/participants", token)
	this.Equal(http.StatusOK, status)

	for name, tenantID := range map[string]string{"another tenant": multiTenantGlobex, "tenant without database": multiTenantWithoutDatabase, "non-UUID tenant": "acme"} {
		this.Run(name, func() {
			status, _, body := this.post(this.Components, "/api/refresh-token", "", `{"tenant":"`+tenantID+`","refreshToken":"`+refreshToken+`"}`)

			this.Equal(http.StatusUnauthorized, status)
			this.JSONEq(`{"message":"invalid refresh token"}`, body)
		})
	}

	status, _, body = this.post(this.Components, "/api/sign-out", "", `{"tenant":"`+multiTenantAcme+`","refreshToken":"`+refreshToken+`"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"signed out"}`, body)
	status, _, _ = this.post(this.Components, "/api/refresh-token", "", `{"tenant":"`+multiTenantAcme+`","refreshToken":"`+refreshToken+`"}`)
	this.Equal(http.StatusUnauthorized, status)
}

func (this *MultiTenantSuite) TestMultiTenant_SignOutOfATenantWithoutDatabaseStillSignsOut() {
	status, _, body := this.post(this.Components, "/api/sign-out", "", `{"tenant":"`+multiTenantWithoutDatabase+`","refreshToken":"anything"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"signed out"}`, body)
}

func (this *MultiTenantSuite) TestMultiTenant_SetsThePasswordFromALinkOfTheChosenTenantOnly() {
	var userID int64
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`INSERT INTO users (email, permission) VALUES ('sara@x.com', 'read') RETURNING id`,
	).Scan(&userID))
	_, err := this.tenantPool(multiTenantAcme).Exec(context.Background(),
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, 'invite', now() + interval '1 hour')`,
		tokens.Hash("sara-invite-token"), userID,
	)
	this.Require().NoError(err)

	for name, tenantID := range map[string]string{"another tenant": multiTenantGlobex, "tenant without database": multiTenantWithoutDatabase} {
		this.Run(name, func() {
			status, _, body := this.post(this.Components, "/api/set-password", "", `{"tenant":"`+tenantID+`","token":"sara-invite-token","password":"sara-correct-horse-battery"}`)

			this.Equal(http.StatusGone, status)
			this.JSONEq(`{"message":"this link is no longer valid, ask your admin for a new one"}`, body)
		})
	}

	status, _, body := this.post(this.Components, "/api/set-password", "", `{"tenant":"`+multiTenantAcme+`","token":"sara-invite-token","password":"sara-correct-horse-battery"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"password set","email":"sara@x.com"}`, body)
	this.signIn(multiTenantAcme, "sara@x.com", "sara-correct-horse-battery")
}

func (this *MultiTenantSuite) TestMultiTenant_RequestsAPasswordResetInTheChosenTenantOnly() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", multiTenantWriterPassword)

	for name, tenantID := range map[string]string{"chosen tenant": multiTenantAcme, "tenant without database": multiTenantWithoutDatabase, "non-UUID tenant": "acme"} {
		this.Run(name, func() {
			status, _, body := this.post(this.Components, "/api/request-password-reset", "", `{"tenant":"`+tenantID+`","email":"`+multiTenantWriterEmail+`"}`)

			this.Equal(http.StatusAccepted, status)
			this.JSONEq(`{"message":"if the email has an account, a link is on its way"}`, body)
		})
	}

	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM outbox_events WHERE type = 'password_reset_requested'`))
	this.Equal(0, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM outbox_events`))
}

func (this *MultiTenantSuite) TestMultiTenant_InviteUserAnswersWithoutTheLink() {
	this.createTenantUser(multiTenantAcme, multiTenantAdminEmail, "admin", multiTenantAdminPassword)
	token := this.signIn(multiTenantAcme, multiTenantAdminEmail, multiTenantAdminPassword).Token

	status, _, body := this.post(this.Components, "/api/invite-user", token, `{"email":"rui@x.com","permission":"read"}`)

	this.Require().Equal(http.StatusOK, status, body)
	var answer map[string]any
	this.Require().NoError(json.Unmarshal([]byte(body), &answer))
	this.Contains(answer, "message")
	this.Contains(answer, "user")
	this.NotContains(answer, "link")
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM outbox_events WHERE type = 'user_invited'`))
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM outbox_events WHERE type = 'invite_email_requested'`))
}
