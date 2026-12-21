package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
)

func (this *MultiTenantSuite) issueLinkInsert(tenantID, email string, tokenHash []byte, expiresAt time.Time) (linkID int64) {
	userID := this.createTenantUser(tenantID, email, "read", multiTenantWriterPassword)
	this.Require().NoError(this.tenantPool(tenantID).QueryRow(context.Background(),
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, 'invite', $3) RETURNING id`,
		tokenHash, userID, expiresAt,
	).Scan(&linkID))

	return linkID
}

func (this *MultiTenantSuite) issueLink(tenantID string, linkID int64) (status int, body string) {
	status, _, body = this.post(this.Components, "/api/issue-link", this.accountsToken(tenantID, "issue-link"), fmt.Sprintf(`{"linkId":%d}`, linkID))
	return status, body
}

func (this *MultiTenantSuite) TestIssueLink_GivesANewTokenAndTheOldOneStopsWorking() {
	linkID := this.issueLinkInsert(multiTenantAcme, "ana@x.com", tokens.Hash("old-token"), time.Now().Add(time.Hour))

	status, body := this.issueLink(multiTenantAcme, linkID)

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal("link issued", this.jsonField(body, "message"))
	token := this.jsonField(body, "token")
	this.Regexp(`^[A-Za-z0-9_-]+$`, token)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM one_time_links WHERE id = $1 AND token_hash = $2`, linkID, tokens.Hash(token)))

	status, _, body = this.post(this.Components, "/api/set-password", "", fmt.Sprintf(`{"tenant":%q,"token":"old-token","password":"ana-correct-horse"}`, multiTenantAcme))
	this.Equal(http.StatusGone, status, body)
	status, _, body = this.post(this.Components, "/api/set-password", "", fmt.Sprintf(`{"tenant":%q,"token":%q,"password":"ana-correct-horse"}`, multiTenantAcme, token))
	this.Equal(http.StatusOK, status, body)
}

func (this *MultiTenantSuite) TestIssueLink_GoneUsedOrExpiredLinkIsGone() {
	usedID := this.issueLinkInsert(multiTenantAcme, "used@x.com", tokens.Hash("used-token"), time.Now().Add(time.Hour))
	_, err := this.tenantPool(multiTenantAcme).Exec(context.Background(), `UPDATE one_time_links SET used_at = now() WHERE id = $1`, usedID)
	this.Require().NoError(err)
	expiredID := this.issueLinkInsert(multiTenantAcme, "expired@x.com", tokens.Hash("expired-token"), time.Now().Add(-time.Minute))

	for name, linkID := range map[string]int64{"gone": 999999, "used": usedID, "expired": expiredID} {
		this.Run(name, func() {
			status, body := this.issueLink(multiTenantAcme, linkID)

			this.Equal(http.StatusGone, status, body)
			this.JSONEq(`{"message":"this link is gone, used or expired"}`, body)
		})
	}
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash("used-token")))
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash("expired-token")))
}

func (this *MultiTenantSuite) TestIssueLink_ALinkOfAnotherTenantIsGone() {
	linkID := this.issueLinkInsert(multiTenantGlobex, "ana@x.com", tokens.Hash("globex-token"), time.Now().Add(time.Hour))

	status, body := this.issueLink(multiTenantAcme, linkID)

	this.Equal(http.StatusGone, status, body)
	this.Equal(1, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash("globex-token")))
}

func (this *MultiTenantSuite) TestIssueLink_AMissingLinkIDIsABadRequest() {
	for _, body := range []string{`{}`, `{"linkId":0}`, `{"linkId":-1}`, `{"linkId":"1"}`} {
		this.Run(body, func() {
			status, _, response := this.post(this.Components, "/api/issue-link", this.accountsToken(multiTenantAcme, "issue-link"), body)

			this.Equal(http.StatusBadRequest, status, response)
			this.JSONEq(`{"message":"issue link invalid input"}`, response)
		})
	}
}
