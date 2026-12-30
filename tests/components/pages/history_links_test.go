package pages_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

var (
	renamedParticipant = model.HistoryParticipant{ID: null.IntFrom(7), Name: "pay", CurrentName: null.StringFrom("payments")}
	deletedParticipant = model.HistoryParticipant{Name: "pay"}
)

func TestHistoryParticipantURLLeadsToWhoItIsToday(t *testing.T) {
	assert.Equal(t, "/participants/payments", pages.HistoryParticipantURL(renamedParticipant))
	assert.Empty(t, pages.HistoryParticipantURL(deletedParticipant))
}

func TestHistoryVersionURLLeadsToTheVersionPageWhileTheParticipantExists(t *testing.T) {
	assert.Equal(t, "/participants/payments/versions/1.4.0", pages.HistoryVersionURL(renamedParticipant, "1.4.0", null.IntFrom(812)))
	assert.Equal(t, "/participants/payments/versions/1.4.0", pages.HistoryVersionURL(renamedParticipant, "1.4.0", null.Int{}))
}

func TestHistoryVersionURLLeadsToThePublicationOfADeletedParticipant(t *testing.T) {
	assert.Equal(t, "/publications/812", pages.HistoryVersionURL(deletedParticipant, "1.4.0", null.IntFrom(812)))
	assert.Empty(t, pages.HistoryVersionURL(deletedParticipant, "1.4.0", null.Int{}))
}

func TestHistoryEnvironmentURLLeadsToTheEnvironmentWhileItExists(t *testing.T) {
	assert.Equal(t, "/environments/3", pages.HistoryEnvironmentURL(model.HistoryEnvironment{ID: null.IntFrom(3), Name: "prod", CurrentName: null.StringFrom("production")}))
	assert.Empty(t, pages.HistoryEnvironmentURL(model.HistoryEnvironment{Name: "prod"}))
}
