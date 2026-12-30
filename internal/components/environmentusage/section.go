package environmentusage

import (
	"embed"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/bidirekt/bidirekt/internal/model"
)

// Templates defines "environment_usage", which draws the RunningRows of an environment.
//
//go:embed environment_usage.html
var Templates embed.FS

type RunningRow struct {
	Participant     string
	ParticipantURL  string
	Version         string
	VersionURL      string
	DecommissionURL string
}

func ToRunningRows(environmentID int64, running []model.RunningParticipant) []RunningRow {
	rows := make([]RunningRow, 0, len(running))
	for _, participant := range running {
		name := participant.Participant.Name
		rows = append(rows, RunningRow{
			Participant:     name,
			ParticipantURL:  pages.ParticipantURL(name),
			Version:         participant.Version,
			VersionURL:      pages.VersionURL(name, participant.Version),
			DecommissionURL: pages.DecommissionURL(name, environmentID),
		})
	}

	return rows
}
