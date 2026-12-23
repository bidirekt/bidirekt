package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
)

func (this *MultiTenantSuite) signInFrom(clientIP, tenantID, email, password string) int {
	req := httptest.NewRequest("POST", "/api/sign-in", strings.NewReader(this.signInBody(tenantID, email, password)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", clientIP)

	status, _, _ := this.send(this.Components, req, "")
	return status
}

func (this *MultiTenantSuite) TestMultiTenant_SignInFailuresPerIPNeverLockAnotherTenant() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", multiTenantWriterPassword)

	for attempt := range 50 {
		email := "nobody" + string(rune('a'+attempt%26)) + string(rune('a'+attempt/26)) + "@example.com"
		this.Require().Equal(http.StatusUnauthorized, this.signInFrom(this.clientIP, multiTenantAcme, email, "wrong-password"))
	}

	this.Equal(http.StatusTooManyRequests, this.signInFrom(this.clientIP, multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))
	this.Equal(http.StatusOK, this.signInFrom(this.clientIP, multiTenantGlobex, multiTenantWriterEmail, multiTenantWriterPassword))
	this.Equal(http.StatusOK, this.signInFrom("10.201.0.1", multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))
}

func (this *MultiTenantSuite) TestMultiTenant_SignInFailuresPerAccountNeverLockAnotherTenant() {
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", multiTenantWriterPassword)

	for range 10 {
		this.Require().Equal(http.StatusUnauthorized, this.signInFrom(this.clientIP, multiTenantAcme, multiTenantWriterEmail, "wrong-password"))
	}

	this.Equal(http.StatusTooManyRequests, this.signInFrom(this.clientIP, multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))
	this.Equal(http.StatusOK, this.signInFrom(this.clientIP, multiTenantGlobex, multiTenantWriterEmail, multiTenantWriterPassword))
	this.Equal(http.StatusOK, this.signInFrom("10.201.0.2", multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))
}

func (this *MultiTenantSuite) TestMultiTenant_ProfilePasswordFailuresNeverLockTheSameUserIDInAnotherTenant() {
	const sharedUUID = "3c2b1a0f-9e8d-4c7b-8a69-5f4e3d2c1b0a"
	tokens := map[string]string{}
	for _, tenantID := range []string{multiTenantAcme, multiTenantGlobex} {
		userID := this.createTenantUser(tenantID, multiTenantWriterEmail, "write", multiTenantWriterPassword)
		_, err := this.tenantPool(tenantID).Exec(context.Background(), `UPDATE users SET uuid = $1 WHERE id = $2`, sharedUUID, userID)
		this.Require().NoError(err)
		tokens[tenantID] = this.signIn(tenantID, multiTenantWriterEmail, multiTenantWriterPassword).Token
	}
	wrongPassword := `{"currentPassword":"not-the-password","newPassword":"another-correct-horse"}`

	for range 10 {
		status, _, body := this.post(this.Components, "/api/update-profile", tokens[multiTenantAcme], wrongPassword)
		this.Require().Equal(http.StatusBadRequest, status, body)
	}

	status, _, _ := this.post(this.Components, "/api/update-profile", tokens[multiTenantAcme], wrongPassword)
	this.Equal(http.StatusTooManyRequests, status)
	status, _, body := this.post(this.Components, "/api/update-profile", tokens[multiTenantGlobex], wrongPassword)
	this.Equal(http.StatusBadRequest, status, body)
}
