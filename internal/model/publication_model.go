package model

import "time"

type Publication struct {
	ID          int64
	Participant HistoryParticipant
	Version     string
	Files       []ContractFile
	PublishedAt time.Time
}
