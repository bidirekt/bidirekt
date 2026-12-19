package issue_link

import (
	"context"
	"fmt"
	"io"
	"strconv"
)

const (
	usage            = "usage: broker issue-link <linkId>"
	exitCodeLinkGone = 3
)

func BindInput(arguments []string) (IssueLinkInput, error) {
	if len(arguments) != 1 {
		return IssueLinkInput{}, fmt.Errorf("expected one link id (%s)", usage)
	}

	linkID, err := strconv.ParseInt(arguments[0], 10, 64)
	if err != nil || linkID < 1 {
		return IssueLinkInput{}, fmt.Errorf("the link id must be a positive integer (%s)", usage)
	}

	return IssueLinkInput{LinkID: linkID}, nil
}

type IssueLinkCommand struct {
	useCase *IssueLinkUseCase
}

func NewIssueLinkCommand(useCase *IssueLinkUseCase) *IssueLinkCommand {
	return &IssueLinkCommand{useCase: useCase}
}

func (this *IssueLinkCommand) Run(ctx context.Context, input IssueLinkInput, stdout, stderr io.Writer) (exitCode int) {
	output, err := this.useCase.Execute(ctx, input)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "issue-link: %v\n", err)
		return 1
	}

	if output.Status == LinkGone {
		_, _ = fmt.Fprintf(stderr, "issue-link: link %d is gone, used or expired\n", input.LinkID)
		return exitCodeLinkGone
	}

	_, _ = fmt.Fprintln(stdout, output.Token)

	return 0
}
