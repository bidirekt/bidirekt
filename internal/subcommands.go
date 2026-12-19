package internal

import (
	"context"
	"fmt"
	"io"

	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/features/create_admin"
	"github.com/bidirekt/bidirekt/internal/features/issue_link"
	"github.com/bidirekt/bidirekt/internal/repository"
)

func Migrate(stderr io.Writer) (exitCode int) {
	return withDatabase("migrate", stderr, func(ctx context.Context, databases components.Databases) int {
		if _, err := components.Migrate(ctx, databases); err != nil {
			_, _ = fmt.Fprintf(stderr, "migrate: %v\n", err)
			return 1
		}

		return 0
	})
}

func CreateAdmin(arguments []string, stdin io.Reader, stdout, stderr io.Writer) (exitCode int) {
	input, err := create_admin.BindInput(arguments, stdin)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "create-admin: %v\n", err)
		return 1
	}

	return withDatabase("create-admin", stderr, func(ctx context.Context, databases components.Databases) int {
		useCase := create_admin.NewCreateAdminUseCase(repository.NewUserRepository(databases))
		return create_admin.NewCreateAdminCommand(useCase).Run(ctx, input, stdout, stderr)
	})
}

func IssueLink(arguments []string, stdout, stderr io.Writer) (exitCode int) {
	input, err := issue_link.BindInput(arguments)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "issue-link: %v\n", err)
		return 1
	}

	return withDatabase("issue-link", stderr, func(ctx context.Context, databases components.Databases) int {
		useCase := issue_link.NewIssueLinkUseCase(repository.NewOneTimeLinkRepository(databases))
		return issue_link.NewIssueLinkCommand(useCase).Run(ctx, input, stdout, stderr)
	})
}

func withDatabase(subcommand string, stderr io.Writer, run func(ctx context.Context, databases components.Databases) int) (exitCode int) {
	databases, err := components.OpenDatabase()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", subcommand, err)
		return 1
	}
	defer databases.Close()

	// repositories and the migrator panic on a database failure
	defer func() {
		if recovered := recover(); recovered != nil {
			_, _ = fmt.Fprintf(stderr, "%s: %v\n", subcommand, recovered)
			exitCode = 1
		}
	}()

	return run(context.Background(), databases)
}
