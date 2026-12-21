package issue_link

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func RegisterAPI(kernel *components.Components) {
	apiHandler := NewIssueLinkApiHandler(NewIssueLinkUseCase(repository.NewOneTimeLinkRepository(kernel.Databases)))
	kernel.Server.Post("/api/issue-link", kernel.AccountsDoor.Require(accounts.PurposeIssueLink), apiHandler.Handle)
}
