package integration_test

import (
	"encoding/json"
	"net/http"
)

func (this *MultiTenantSuite) TestDeleteParticipant_OnlyTheSignedInAdminDeletesInItsTenant() {
	for _, tenantID := range []string{multiTenantAcme, multiTenantGlobex} {
		this.createTenantUser(tenantID, multiTenantAdminEmail, "admin", multiTenantAdminPassword)
		token := this.signIn(tenantID, multiTenantAdminEmail, multiTenantAdminPassword).Token
		status, _, body := this.post(this.Components, "/api/participants", token, `{"participant":"stafit-app"}`)
		this.Require().Equal(http.StatusOK, status, body)
	}
	token := this.signIn(multiTenantAcme, multiTenantAdminEmail, multiTenantAdminPassword).Token

	for _, permission := range []string{"read", "write"} {
		status, _, body := this.post(this.Components, "/api/create-api-key", token, `{"name":"`+permission+`-ci","permission":"`+permission+`"}`)
		this.Require().Equal(http.StatusOK, status, body)
		var created struct {
			Key string `json:"key"`
		}
		this.Require().NoError(json.Unmarshal([]byte(body), &created))

		status, _, body = this.get(this.Components, "/api/show-participant-deletion?participant=stafit-app", created.Key)
		this.Equal(http.StatusForbidden, status)
		this.JSONEq(`{"message":"forbidden"}`, body)
		status, _, body = this.post(this.Components, "/api/delete-participant", created.Key, `{"participant":"stafit-app"}`)
		this.Equal(http.StatusForbidden, status)
		this.JSONEq(`{"message":"forbidden"}`, body)
	}
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM participants`))

	status, _, body := this.get(this.Components, "/api/show-participant-deletion?participant=stafit-app", token)
	this.Equal(http.StatusOK, status, body)
	status, _, body = this.post(this.Components, "/api/delete-participant", token, `{"participant":"stafit-app"}`)
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"participant deleted"}`, body)
	this.Equal(0, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM participants`))
	this.Equal(1, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM participants`))
}
