package sign_out

import (
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
)

type SignOutApiHandler struct {
	useCase *SignOutUseCase
}

func NewSignOutApiHandler(useCase *SignOutUseCase) *SignOutApiHandler {
	return &SignOutApiHandler{useCase: useCase}
}

func (this *SignOutApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &SignOutRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.RefreshToken == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, SignOutInvalidInputMessage)
	}

	this.useCase.Execute(ctx.Context(), SignOutInput{SessionIDHash: tokens.Hash(requestBody.RefreshToken), Kind: model.SessionRefresh})

	return RespondSignedOut(ctx)
}

func RespondSignedOut(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(SignOutResponseBody{Message: SignedOutMessage})
}
