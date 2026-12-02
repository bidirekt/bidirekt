package validations

import (
	"errors"
	"regexp"
)

const participantNameMaxLength = 42

var participantNameShape = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)*$`)

func ParticipantName(value string) error {
	if !participantNameShape.MatchString(value) {
		return errors.New("must be lowercase letters and digits, words joined by _ or -")
	}

	if len(value) > participantNameMaxLength {
		return errors.New("must be at most 42 characters")
	}

	return nil
}
