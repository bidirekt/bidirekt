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
	generateLinkApiPath     = "/api/generate-link"
	generateLinkApiEmail    = "gil@x.com"
	generateLinkApiPassword = "gil-correct-horse-battery"
)

func (this *IntegrationSuite) generateLinkApiUUIDOf(email string) string {
	var userUUID string
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT uuid::text FROM users WHERE email = $1`, email).Scan(&userUUID))

	return userUUID
}

func (this *IntegrationSuite) TestGenerateLinkApi_GivesAnActiveUserAResetLinkAndAnInvitedOneAnInviteLink() {
	invitedID := this.createActiveUser("invited@x.com", model.PermissionRead, generateLinkApiPassword)
	this.setUserState(invitedID, model.UserInvited)
	this.createActiveUser(generateLinkApiEmail, model.PermissionWrite, generateLinkApiPassword)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for email, purpose := range map[string]string{generateLinkApiEmail: "reset", "invited@x.com": "invite"} {
		this.Run(email, func() {
			status, _, body := this.postWithToken(generateLinkApiPath, adminToken, `{"uuid":"`+this.generateLinkApiUUIDOf(email)+`"}`)
			this.Require().Equal(http.StatusOK, status, body)

			var response struct {
				Message          string    `json:"message"`
				Email            string    `json:"email"`
				Purpose          string    `json:"purpose"`
				Link             string    `json:"link"`
				ExpiresAt        time.Time `json:"expiresAt"`
				ReplacedOpenLink bool      `json:"replacedOpenLink"`
			}
			this.Require().NoError(json.Unmarshal([]byte(body), &response))
			this.Equal("link generated", response.Message)
			this.Equal(email, response.Email)
			this.Equal(purpose, response.Purpose)
			this.False(response.ReplacedOpenLink)
			this.WithinDuration(time.Now().Add(24*time.Hour), response.ExpiresAt, time.Minute)
			token, found := strings.CutPrefix(response.Link, suitePublicURL+"/set-password?token=")
			this.Require().True(found, response.Link)
			var storedPurpose string
			this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT purpose FROM one_time_links WHERE token_hash = $1`, tokens.Hash(token)).Scan(&storedPurpose))
			this.Equal(purpose, storedPurpose)
		})
	}
}

func (this *IntegrationSuite) TestGenerateLinkApi_Refusals() {
	deactivatedID := this.createActiveUser(generateLinkApiEmail, model.PermissionWrite, generateLinkApiPassword)
	this.setUserState(deactivatedID, model.UserDeactivated)
	adminToken := this.signInToApi(suiteAdminEmail, suiteAdminSecret)

	for name, refused := range map[string]struct {
		body     string
		status   int
		response string
	}{
		"malformed uuid": {`{"uuid":"gil"}`, http.StatusBadRequest, `{"message":"generate link invalid input"}`},
		"missing uuid":   {`{}`, http.StatusBadRequest, `{"message":"generate link invalid input"}`},
		"unknown uuid":   {`{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`, http.StatusNotFound, `{"message":"user not found"}`},
		"the admin":      {`{"uuid":"` + this.generateLinkApiUUIDOf(suiteAdminEmail) + `"}`, http.StatusForbidden, `{"message":"forbidden"}`},
		"deactivated":    {`{"uuid":"` + this.generateLinkApiUUIDOf(generateLinkApiEmail) + `"}`, http.StatusConflict, `{"message":"deactivated users cannot get a link"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(generateLinkApiPath, adminToken, refused.body)

			this.Equal(refused.status, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(0, this.countRows("one_time_links"))
}

func (this *IntegrationSuite) TestGenerateLinkApi_AWriterIsForbidden() {
	status, body := this.post(generateLinkApiPath, `{"uuid":"`+this.generateLinkApiUUIDOf(suiteWriterEmail)+`"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
}

func (this *IntegrationSuite) TestGenerateLinkApi_NeedsAToken() {
	status, _, body := this.postWithToken(generateLinkApiPath, "", `{"uuid":"0b7e5c2a-4f1d-4c8e-9a3b-6d2f1e0c9b8a"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
