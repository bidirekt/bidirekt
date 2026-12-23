package issue_link

import (
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type IssueLinkApiHandler struct {
	useCase *IssueLinkUseCase
}

func NewIssueLinkApiHandler(useCase *IssueLinkUseCase) *IssueLinkApiHandler {
	return &IssueLinkApiHandler{useCase: useCase}
}

func (this *IssueLinkApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &IssueLinkRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.LinkID < 1 {
		return respond.Problem(ctx, fiber.StatusBadRequest, IssueLinkInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), IssueLinkInput{LinkID: requestBody.LinkID})
	if err != nil {
		return err
	}

	if output.Status == LinkGone {
		return respond.Problem(ctx, fiber.StatusGone, LinkGoneMessage)
	}

	return ctx.Status(fiber.StatusOK).JSON(LinkIssuedResponseBody{Message: LinkIssuedMessage, Token: output.Token})
}
