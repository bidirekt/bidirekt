package create_admin

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const usage = "usage: broker create-admin --email <email> < password-hash"

func BindInput(arguments []string, stdin io.Reader) (CreateAdminInput, error) {
	flags := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	email := flags.String("email", "", "")

	if err := flags.Parse(arguments); err != nil {
		return CreateAdminInput{}, fmt.Errorf("%w (%s)", err, usage)
	}

	if flags.NArg() > 0 {
		return CreateAdminInput{}, fmt.Errorf("unexpected argument %q (%s)", flags.Arg(0), usage)
	}

	if *email == "" {
		return CreateAdminInput{}, errors.New("--email is required (" + usage + ")")
	}

	passwordHash, err := io.ReadAll(stdin)
	if err != nil {
		return CreateAdminInput{}, fmt.Errorf("reading the password hash from stdin: %w", err)
	}

	return CreateAdminInput{Email: *email, PasswordHash: strings.TrimSpace(string(passwordHash))}, nil
}

type CreateAdminCommand struct {
	useCase *CreateAdminUseCase
}

func NewCreateAdminCommand(useCase *CreateAdminUseCase) *CreateAdminCommand {
	return &CreateAdminCommand{useCase: useCase}
}

func (this *CreateAdminCommand) Run(ctx context.Context, input CreateAdminInput, stdout, stderr io.Writer) (exitCode int) {
	output := this.useCase.Execute(ctx, input)

	switch output.Status {
	case AdminCreated:
		_, _ = fmt.Fprintf(stdout, "created the admin %s\n", output.User.Email)
		return 0
	case AdminAlreadyCreated:
		_, _ = fmt.Fprintf(stdout, "the admin %s already exists, nothing changed\n", output.User.Email)
		return 0
	case EmailInvalid:
		_, _ = fmt.Fprintln(stderr, "create-admin: --email is not a valid email address")
	case PasswordHashInvalid:
		_, _ = fmt.Fprintln(stderr, "create-admin: stdin is not an argon2id PHC string ($argon2id$v=19$m=<memory>,t=<time>,p=<threads>$<salt>$<key>)")
	case AnotherAdminExists:
		_, _ = fmt.Fprintln(stderr, "create-admin: another admin already exists")
	case EmailTakenByAnotherUser:
		_, _ = fmt.Fprintln(stderr, "create-admin: a user who is not the admin already has this email")
	}

	return 1
}
