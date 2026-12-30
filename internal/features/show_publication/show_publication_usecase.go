package show_publication

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ShowPublicationStatus int

const (
	PublicationFound ShowPublicationStatus = iota
	PublicationNotFound
)

type ShowPublicationInput struct {
	PublicationID int64
}

type ShowPublicationOutput struct {
	Status      ShowPublicationStatus
	Publication *model.Publication
}

type ShowPublicationUseCase struct {
	contractVersionPageRepository *repository.ContractVersionPageRepository
}

func NewShowPublicationUseCase(contractVersionPageRepository *repository.ContractVersionPageRepository) *ShowPublicationUseCase {
	return &ShowPublicationUseCase{contractVersionPageRepository: contractVersionPageRepository}
}

func (this *ShowPublicationUseCase) Execute(ctx context.Context, input ShowPublicationInput) ShowPublicationOutput {
	publication, found := this.contractVersionPageRepository.FindPublication(ctx, input.PublicationID)
	if !found {
		return ShowPublicationOutput{Status: PublicationNotFound}
	}

	return ShowPublicationOutput{Status: PublicationFound, Publication: publication}
}
