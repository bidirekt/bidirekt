package environmentusage

import "github.com/bidirekt/bidirekt/internal/model"

type RunningBody struct {
	Participant string `json:"participant"`
	Version     string `json:"version"`
}

func ToRunningBodies(running []model.RunningParticipant) []RunningBody {
	bodies := make([]RunningBody, 0, len(running))
	for _, participant := range running {
		bodies = append(bodies, RunningBody{Participant: participant.Participant.Name, Version: participant.Version})
	}

	return bodies
}
