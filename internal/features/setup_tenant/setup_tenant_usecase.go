package setup_tenant

import (
	"context"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/internal/validations"
)

type SetupTenantStatus int

const (
	AdminCreated SetupTenantStatus = iota
	AdminAlreadyCreated
	EmailInvalid
	AnotherAdminExists
	EmailTakenByAnotherUser
)

type SetupTenantInput struct {
	TenantID string
	Email    string
}

type SetupTenantOutput struct {
	Status SetupTenantStatus
	User   *model.User
}

type SetupTenantUseCase struct {
	userRepository *repository.UserRepository
}

func NewSetupTenantUseCase(userRepository *repository.UserRepository) *SetupTenantUseCase {
	return &SetupTenantUseCase{userRepository: userRepository}
}

func (this *SetupTenantUseCase) Execute(ctx context.Context, input SetupTenantInput) (SetupTenantOutput, error) {
	if validations.Email(input.Email) != nil {
		return SetupTenantOutput{Status: EmailInvalid}, nil
	}

	link, _, err := onetimelinks.New(time.Now())
	if err != nil {
		return SetupTenantOutput{}, err
	}

	link.Purpose = model.LinkPurposeInvite
	admin := &model.User{Email: input.Email}
	if this.userRepository.CreateTenantAdmin(ctx, input.TenantID, admin, link) {
		return SetupTenantOutput{Status: AdminCreated, User: admin}, nil
	}

	existing, found := this.userRepository.FindByEmail(ctx, input.Email)
	if found && existing.Permission == model.PermissionAdmin {
		return SetupTenantOutput{Status: AdminAlreadyCreated, User: existing}, nil
	}

	if this.userRepository.AdminExists(ctx) {
		return SetupTenantOutput{Status: AnotherAdminExists}, nil
	}

	return SetupTenantOutput{Status: EmailTakenByAnotherUser}, nil
}
