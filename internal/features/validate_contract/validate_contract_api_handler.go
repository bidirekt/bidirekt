package validate_contract

import (
	"encoding/json"

	"github.com/bidirekt/bidirekt/internal/components/access"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/validations"
	"github.com/gofiber/fiber/v3"
)

type ValidateContractApiHandler struct {
	useCase           *ValidateContractUseCase
	violationReporter *violationreport.Reporter
}

func NewValidateContractApiHandler(useCase *ValidateContractUseCase, violationReporter *violationreport.Reporter) *ValidateContractApiHandler {
	return &ValidateContractApiHandler{useCase: useCase, violationReporter: violationReporter}
}

func (this *ValidateContractApiHandler) Handle(ctx fiber.Ctx) error {
	if !access.Allows(ctx, model.PermissionRead) {
		return this.respondForbidden(ctx)
	}

	requestBody := &ValidateContractRequestBody{}
	if err := json.Unmarshal(ctx.Body(), requestBody); err != nil {
		return this.respondInvalidInput(ctx)
	}

	if !hasBothOrNeither(requestBody.Participant, requestBody.Environment) || len(requestBody.Contracts) == 0 || contractfiles.HasBlankSource(requestBody.Contracts) {
		return this.respondInvalidInput(ctx)
	}

	output, err := this.useCase.Execute(ctx.Context(), ValidateContractInput{
		ParticipantName: requestBody.Participant,
		EnvironmentName: requestBody.Environment,
		Contracts:       requestBody.Contracts,
	})
	if err != nil {
		return err
	}

	switch output.Status {
	case ParticipantNotFound:
		return this.respondNotFound(ctx, ParticipantNotFoundMessage)
	case EnvironmentNotFound:
		return this.respondNotFound(ctx, EnvironmentNotFoundMessage)
	case ContractFilesUnreadable:
		return this.respondBadRequest(ctx, output.ReadError)
	case ContractValidationFailed:
		return this.respondValidationFailed(ctx, output.Violations)
	case ContractSyntaxValidated:
		return this.respondSyntaxValidated(ctx)
	}

	return ctx.Status(fiber.StatusOK).JSON(ValidateContractResponseBody{
		Message:     ContractValidatedMessage,
		Participant: output.Participant,
		Environment: output.Environment,
		Deployable:  output.Deployable,
		Results:     output.Results,
	})
}

func hasBothOrNeither(participant, environment string) bool {
	if participant == "" && environment == "" {
		return true
	}

	return validations.UnpaddedValue(participant) == nil && validations.UnpaddedValue(environment) == nil
}

func (this *ValidateContractApiHandler) respondForbidden(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusForbidden).JSON(ValidateContractErrorResponseBody{
		Message: access.ForbiddenMessage,
	})
}

func (this *ValidateContractApiHandler) respondInvalidInput(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(ValidateContractErrorResponseBody{
		Message: ContractInvalidInputMessage,
	})
}

func (this *ValidateContractApiHandler) respondBadRequest(ctx fiber.Ctx, message string) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(ValidateContractErrorResponseBody{
		Message: message,
	})
}

func (this *ValidateContractApiHandler) respondValidationFailed(ctx fiber.Ctx, violations []violation.Violation) error {
	return ctx.Status(fiber.StatusBadRequest).JSON(ValidateContractValidationResponseBody{
		Message:    ContractValidationFailedMessage,
		Violations: this.violationReporter.ToViolationBodies(violations),
	})
}

func (this *ValidateContractApiHandler) respondNotFound(ctx fiber.Ctx, message string) error {
	return ctx.Status(fiber.StatusNotFound).JSON(ValidateContractErrorResponseBody{
		Message: message,
	})
}

func (this *ValidateContractApiHandler) respondSyntaxValidated(ctx fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(ValidateContractSyntaxResponseBody{
		Message: ContractValidatedMessage,
	})
}
