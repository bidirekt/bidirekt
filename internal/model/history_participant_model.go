package model

import "github.com/guregu/null"

// HistoryParticipant is who a publication, a check or a deployment is of: Name is the name of the day it was written,
// CurrentName today's one. ID and CurrentName are null once the participant was deleted.
type HistoryParticipant struct {
	ID          null.Int
	Name        string
	CurrentName null.String
}

func NewHistoryParticipant(id int64, name string) HistoryParticipant {
	return HistoryParticipant{ID: null.IntFrom(id), Name: name, CurrentName: null.StringFrom(name)}
}
