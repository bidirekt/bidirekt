package model

import "github.com/guregu/null"

// HistoryEnvironment is where a check or a deployment happened: Name is the name of the day it was written,
// CurrentName today's one. ID and CurrentName are null once the environment was deleted.
type HistoryEnvironment struct {
	ID          null.Int
	Name        string
	CurrentName null.String
}

func NewHistoryEnvironment(id int64, name string) HistoryEnvironment {
	return HistoryEnvironment{ID: null.IntFrom(id), Name: name, CurrentName: null.StringFrom(name)}
}
