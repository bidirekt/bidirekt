package request_password_reset

import (
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type RequestPasswordResetApiHandler struct {
	useCase *RequestPasswordResetUseCase
}

func NewRequestPasswordResetApiHandler(useCase *RequestPasswordResetUseCase) *RequestPasswordResetApiHandler {
	return &RequestPasswordResetApiHandler{useCase: useCase}
}

func (this *RequestPasswordResetApiHandler) Handle(ctx fiber.Ctx) error {
	requestBody := &RequestPasswordResetRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.Email == "" {
		return respond.Problem(ctx, fiber.StatusBadRequest, RequestPasswordResetInvalidInputMessage)
	}

	if _, err := this.useCase.Execute(ctx.Context(), RequestPasswordResetInput{Email: requestBody.Email}); err != nil {
		return err
	}

	return RespondResetRequested(ctx)
}

func RespondResetRequested(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusAccepted).JSON(RequestPasswordResetResponseBody{Message: PasswordResetRequestedMessage})
}
