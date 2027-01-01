package validate_contract

import (
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	ContractValidatedMessage        string = "contract validated successfully"
	ContractInvalidInputMessage     string = "contract invalid input"
	ContractValidationFailedMessage string = "contract validation failed"
	ParticipantNotFoundMessage      string = "participant not found"
	EnvironmentNotFoundMessage      string = "environment not found"
)

type ValidateContractRequestBody struct {
	Participant string               `json:"participant"`
	Environment string               `json:"environment"`
	Contracts   []model.ContractFile `json:"contracts"`
}

type ValidateContractResponseBody struct {
	Message     string `json:"message"`
	Participant string `json:"participant"`
	Environment string `json:"environment"`
	Deployable  bool   `json:"deployable"`
	breakreport.Report
}

type ValidateContractSyntaxResponseBody struct {
	Message string `json:"message"`
}

type ValidateContractErrorResponseBody struct {
	Message string `json:"message"`
}

type ValidateContractValidationResponseBody struct {
	Message    string                          `json:"message"`
	Violations []violationreport.ViolationBody `json:"violations"`
}
