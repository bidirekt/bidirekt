package integration_test

import (
	"context"
	"fmt"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/features/issue_link"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func (this *IntegrationSuite) issueLinkUseCaseExecute(linkID int64) issue_link.IssueLinkOutput {
	useCase := issue_link.NewIssueLinkUseCase(repository.NewOneTimeLinkRepository(this.Components.Databases))
	output, err := useCase.Execute(context.Background(), issue_link.IssueLinkInput{LinkID: linkID})
	this.Require().NoError(err)

	return output
}

func (this *IntegrationSuite) issueLinkUseCaseInsertLink(tokenHash []byte, expiresAt time.Time) (linkID int64) {
	ctx := context.Background()

	var userID int64
	this.Require().NoError(this.Pool.QueryRow(ctx,
		`INSERT INTO users (email, permission) VALUES ($1, 'read') RETURNING id`, fmt.Sprintf("%x@acme.com", tokenHash[:4]),
	).Scan(&userID))
	this.Require().NoError(this.Pool.QueryRow(ctx,
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, 'invite', $3) RETURNING id`,
		tokenHash, userID, expiresAt,
	).Scan(&linkID))

	return linkID
}

func (this *IntegrationSuite) issueLinkUseCaseLinksWithHash(tokenHash []byte) int {
	var count int
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokenHash,
	).Scan(&count))

	return count
}

func (this *IntegrationSuite) TestIssueLinkUseCase_UsableLinkGetsANewTokenAndTheOldOneStopsWorking() {
	oldHash := tokens.Hash("old-token")
	expiresAt := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	linkID := this.issueLinkUseCaseInsertLink(oldHash, expiresAt)

	output := this.issueLinkUseCaseExecute(linkID)

	this.Require().Equal(issue_link.LinkIssued, output.Status)
	this.Regexp(`^[A-Za-z0-9_-]+$`, output.Token)
	var storedHash []byte
	var storedExpiresAt time.Time
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT token_hash, expires_at FROM one_time_links WHERE id = $1`, linkID,
	).Scan(&storedHash, &storedExpiresAt))
	this.Equal(tokens.Hash(output.Token), storedHash)
	this.True(expiresAt.Equal(storedExpiresAt))
	this.Equal(0, this.issueLinkUseCaseLinksWithHash(oldHash))
	this.Equal(0, this.countRows("outbox_events"))
}

func (this *IntegrationSuite) TestIssueLinkUseCase_EachCallReplacesTheTokenAgain() {
	linkID := this.issueLinkUseCaseInsertLink(tokens.Hash("old-token"), time.Now().Add(time.Hour))

	first := this.issueLinkUseCaseExecute(linkID)
	second := this.issueLinkUseCaseExecute(linkID)

	this.Require().Equal(issue_link.LinkIssued, first.Status)
	this.Require().Equal(issue_link.LinkIssued, second.Status)
	this.NotEqual(first.Token, second.Token)
	this.Equal(0, this.issueLinkUseCaseLinksWithHash(tokens.Hash(first.Token)))
	this.Equal(1, this.issueLinkUseCaseLinksWithHash(tokens.Hash(second.Token)))
}

func (this *IntegrationSuite) TestIssueLinkUseCase_GoneUsedOrExpiredLinkIsGone() {
	usedID := this.issueLinkUseCaseInsertLink(tokens.Hash("used-token"), time.Now().Add(time.Hour))
	_, err := this.Pool.Exec(context.Background(), `UPDATE one_time_links SET used_at = now() WHERE id = $1`, usedID)
	this.Require().NoError(err)
	expiredID := this.issueLinkUseCaseInsertLink(tokens.Hash("expired-token"), time.Now().Add(-time.Minute))

	for name, linkID := range map[string]int64{"gone": 999999, "used": usedID, "expired": expiredID} {
		output := this.issueLinkUseCaseExecute(linkID)

		this.Equal(issue_link.LinkGone, output.Status, name)
		this.Empty(output.Token, name)
	}
	this.Equal(1, this.issueLinkUseCaseLinksWithHash(tokens.Hash("used-token")))
	this.Equal(1, this.issueLinkUseCaseLinksWithHash(tokens.Hash("expired-token")))
}
