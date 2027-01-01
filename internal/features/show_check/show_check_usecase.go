package show_check

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

type ShowCheckStatus int

const (
	CheckFound ShowCheckStatus = iota
	CheckNotFound
)

type ShowCheckInput struct {
	CheckID int64
}

type ShowCheckOutput struct {
	Status          ShowCheckStatus
	Check           *model.CompatibilityCheck
	Report          breakreport.StoredReport
	CounterpartURLs map[string]string
}

type ShowCheckUseCase struct {
	compatibilityRepository *repository.CompatibilityRepository
	reportReader            *breakreport.Reader
	protocolLinks           *repository.ProtocolLinks
}

func NewShowCheckUseCase(
	compatibilityRepository *repository.CompatibilityRepository,
	reportReader *breakreport.Reader,
	protocolLinks *repository.ProtocolLinks,
) *ShowCheckUseCase {
	return &ShowCheckUseCase{compatibilityRepository: compatibilityRepository, reportReader: reportReader, protocolLinks: protocolLinks}
}

func (this *ShowCheckUseCase) Execute(ctx context.Context, input ShowCheckInput) ShowCheckOutput {
	check, found := this.compatibilityRepository.FindCheck(ctx, input.CheckID)
	if !found {
		return ShowCheckOutput{Status: CheckNotFound}
	}

	report := this.reportReader.FromStoredCheck(*check, this.compatibilityRepository.ListResultsOfChecks(ctx, []int64{check.ID})[check.ID])

	return ShowCheckOutput{Status: CheckFound, Check: check, Report: report, CounterpartURLs: this.counterpartURLs(ctx, report)}
}

func (this *ShowCheckUseCase) counterpartURLs(ctx context.Context, report breakreport.StoredReport) map[string]string {
	urls := map[string]string{}
	for _, counterpart := range report.Counterparts {
		if counterpart.Registered {
			continue
		}

		if url, found := this.protocolLinks.CounterpartURL(ctx, counterpart.Name); found {
			urls[counterpart.Name] = url
		}
	}

	return urls
}
