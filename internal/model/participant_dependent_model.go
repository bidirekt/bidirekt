package model

// ParticipantDependent is a participant that depends on another, with the environments where the version that
// depends on it runs and whether its newest published version does.
type ParticipantDependent struct {
	Name            string
	Environments    []string
	NewestPublished bool
}
