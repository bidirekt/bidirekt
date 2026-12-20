package invite_user

import (
	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/respond"
	"github.com/gofiber/fiber/v3"
)

type InviteUserApiHandler struct {
	useCase          *InviteUserUseCase
	createLinkAnswer bool
}

func NewInviteUserApiHandler(useCase *InviteUserUseCase, createLinkAnswer bool) *InviteUserApiHandler {
	return &InviteUserApiHandler{useCase: useCase, createLinkAnswer: createLinkAnswer}
}

func (this *InviteUserApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.IsAdmin(ctx) {
		return respond.Problem(ctx, fiber.StatusForbidden, access.ForbiddenMessage)
	}

	requestBody := &InviteUserRequestBody{}
	if err := ctx.Bind().JSON(requestBody); err != nil || requestBody.UUID != nil {
		return respond.Problem(ctx, fiber.StatusBadRequest, InviteUserInvalidInputMessage)
	}

	output, err := this.useCase.Execute(ctx.Context(), InviteUserInput{
		Email:            requestBody.Email,
		Permission:       requestBody.Permission,
		CreateLinkAnswer: this.createLinkAnswer,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case EmailInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, EmailInvalidMessage)
	case PermissionInvalid:
		return respond.Problem(ctx, fiber.StatusBadRequest, PermissionInvalidMessage)
	case EmailAlreadyInUse:
		return ctx.Status(fiber.StatusConflict).JSON(EmailAlreadyInUseResponseBody{
			Message: EmailAlreadyInUseMessage,
			User:    toUserBody(output.User),
		})
	}

	return ctx.Status(fiber.StatusOK).JSON(toUserInvitedResponseBody(output))
}
