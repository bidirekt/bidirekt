package repository

type ReplaceOpenLinkOutcome int

const (
	OpenLinkReplaced ReplaceOpenLinkOutcome = iota
	LinkUserNotFound
	LinkUserDeactivated
)

// ReplaceOpenLinkResult carries the user's Email unless the Outcome is LinkUserNotFound, and ReplacedUsable only when it is OpenLinkReplaced.
type ReplaceOpenLinkResult struct {
	Outcome        ReplaceOpenLinkOutcome
	Email          string
	ReplacedUsable bool
}
