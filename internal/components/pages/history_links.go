package pages

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

// HistoryParticipantURL leads to who the participant of a history row is today, and is empty once it was deleted.
func HistoryParticipantURL(participant model.HistoryParticipant) string {
	if !participant.CurrentName.Valid {
		return ""
	}

	return ParticipantURL(participant.CurrentName.String)
}

// HistoryVersionURL leads to the version page while the participant exists, and to its publication, if any, after that.
func HistoryVersionURL(participant model.HistoryParticipant, version string, publicationID null.Int) string {
	if participant.CurrentName.Valid {
		return VersionURL(participant.CurrentName.String, version)
	}
	if publicationID.Valid {
		return "/publications/" + strconv.FormatInt(publicationID.Int64, 10)
	}

	return ""
}

// HistoryEnvironmentURL is empty once the environment was deleted.
func HistoryEnvironmentURL(environment model.HistoryEnvironment) string {
	if !environment.ID.Valid {
		return ""
	}

	return "/environments/" + strconv.FormatInt(environment.ID.Int64, 10)
}
