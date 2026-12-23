package integration_test

import (
	"context"
	"fmt"
	"net/http"

	"github.com/bidirekt/bidirekt/internal/components/passwords"
)

const (
	setInitialPasswordEmail    = "owner@acme.com"
	setInitialPasswordPassword = "owner-correct-horse"
)

func (this *MultiTenantSuite) setInitialPassword(tenantID, email, password string) (status int, body string) {
	status, _, body = this.post(this.Components, "/api/set-initial-password", this.initialPasswordToken(tenantID, email), fmt.Sprintf(`{"password":%q}`, password))
	return status, body
}

func (this *MultiTenantSuite) setInitialPasswordSetUpTenant() (accountReadyToken string) {
	status, body := this.setupTenant(multiTenantAcme, setInitialPasswordEmail)
	this.Require().Equal(http.StatusCreated, status, body)

	var linkID int64
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(), `SELECT id FROM one_time_links`).Scan(&linkID))
	status, body = this.issueLink(multiTenantAcme, linkID)
	this.Require().Equal(http.StatusOK, status, body)

	return this.jsonField(body, "token")
}

func (this *MultiTenantSuite) TestSetInitialPassword_SetsThePasswordAndRetiresTheAccountReadyLink() {
	accountReadyToken := this.setInitialPasswordSetUpTenant()

	status, body := this.setInitialPassword(multiTenantAcme, setInitialPasswordEmail, setInitialPasswordPassword)

	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(fmt.Sprintf(`{"message":"password set","email":%q}`, setInitialPasswordEmail), body)
	var passwordHash string
	this.Require().NoError(this.tenantPool(multiTenantAcme).QueryRow(context.Background(),
		`SELECT password_hash FROM users WHERE email = $1`, setInitialPasswordEmail,
	).Scan(&passwordHash))
	this.True(passwords.Verify(setInitialPasswordPassword, passwordHash))
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM one_time_links`))

	status, _, body = this.post(this.Components, "/api/set-password", "",
		fmt.Sprintf(`{"tenant":%q,"token":%q,"password":"another-correct-horse"}`, multiTenantAcme, accountReadyToken))
	this.Equal(http.StatusGone, status, body)
	this.signIn(multiTenantAcme, setInitialPasswordEmail, setInitialPasswordPassword)
}

func (this *MultiTenantSuite) TestSetInitialPassword_APasswordAlreadySetIsAConflict() {
	this.setInitialPasswordSetUpTenant()
	status, body := this.setInitialPassword(multiTenantAcme, setInitialPasswordEmail, setInitialPasswordPassword)
	this.Require().Equal(http.StatusOK, status, body)

	status, body = this.setInitialPassword(multiTenantAcme, setInitialPasswordEmail, "another-correct-horse")

	this.Equal(http.StatusConflict, status, body)
	this.JSONEq(`{"message":"password already set"}`, body)
	this.signIn(multiTenantAcme, setInitialPasswordEmail, setInitialPasswordPassword)
}

func (this *MultiTenantSuite) TestSetInitialPassword_NoSuchAdminIsNotFound() {
	this.setInitialPasswordSetUpTenant()
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)

	for name, email := range map[string]string{"unknown email": "nobody@acme.com", "not the admin": multiTenantWriterEmail, "no email": ""} {
		this.Run(name, func() {
			status, body := this.setInitialPassword(multiTenantAcme, email, setInitialPasswordPassword)

			this.Equal(http.StatusNotFound, status, body)
			this.JSONEq(`{"message":"no such admin"}`, body)
		})
	}
}

func (this *MultiTenantSuite) TestSetInitialPassword_AnInvalidPasswordIsABadRequest() {
	this.setInitialPasswordSetUpTenant()

	status, body := this.setInitialPassword(multiTenantAcme, setInitialPasswordEmail, "short")

	this.Equal(http.StatusBadRequest, status, body)
	this.JSONEq(`{"message":"the password must have 8 to 128 characters"}`, body)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM users WHERE password_hash IS NULL`))
}

func (this *MultiTenantSuite) TestSetInitialPassword_TheAdminCannotSignInBeforeIt() {
	this.setInitialPasswordSetUpTenant()

	status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(multiTenantAcme, setInitialPasswordEmail, setInitialPasswordPassword))

	this.Equal(http.StatusUnauthorized, status, body)
	this.JSONEq(multiTenantInvalidCredentials, body)
}
