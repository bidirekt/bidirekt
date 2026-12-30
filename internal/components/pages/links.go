package pages

import "net/url"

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
