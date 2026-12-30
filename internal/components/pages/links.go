package pages

import (
	"net/url"
	"strconv"
)

func ParticipantURL(participantName string) string {
	return "/participants/" + url.PathEscape(participantName)
}

// VersionURL is empty for a version whose page no path can reach: "." and ".." are resolved away from it.
func VersionURL(participantName, version string) string {
	if version == "" || version == "." || version == ".." {
		return ""
	}

	return ParticipantURL(participantName) + "/versions/" + url.PathEscape(version)
}

func DecommissionURL(participantName string, environmentID int64) string {
	return ParticipantURL(participantName) + "/environments/" + strconv.FormatInt(environmentID, 10) + "/decommission"
}

func ReactivationURL(participantName string, decommissionID int64) string {
	return ParticipantURL(participantName) + "/decommissions/" + strconv.FormatInt(decommissionID, 10) + "/reactivate"
}
