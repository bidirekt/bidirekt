package integration_test

import (
	"net/http"
)

var accountsRoutesPaths = []string{"/api/setup-tenant", "/api/issue-link", "/api/set-initial-password"}

func (this *IntegrationSuite) TestAccountsRoutes_AreBehindTheBearerDoorInSingleTenantMode() {
	for _, path := range accountsRoutesPaths {
		this.Run(path, func() {
			status, header, body := this.postWithToken(path, "", `{"email":"owner@acme.com","linkId":1,"password":"owner-correct-horse"}`)

			this.Equal(http.StatusUnauthorized, status, body)
			this.JSONEq(`{"message":"unauthenticated"}`, body)
			this.Equal("Bearer", header.Get("WWW-Authenticate"))
		})
	}
}

func (this *IntegrationSuite) TestAccountsRoutes_AreNotRoutesInSingleTenantMode() {
	for _, path := range accountsRoutesPaths {
		this.Run(path, func() {
			status, body := this.post(path, `{"email":"owner@acme.com","linkId":1,"password":"owner-correct-horse"}`)

			this.Equal(http.StatusNotFound, status, body)
		})
	}
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestAccountsRoutes_LeaveTheTenantTableEmptyInSingleTenantMode() {
	this.Equal(0, this.countRows("tenant"))
}
