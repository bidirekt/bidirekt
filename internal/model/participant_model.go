package model

type Participant struct {
	ID   int64
	Name string
	// Decommissioned is whether it was decommissioned in every environment where it ran.
	Decommissioned bool
}

func NewParticipant(name string) *Participant {
	return &Participant{
		Name: name,
	}
}
