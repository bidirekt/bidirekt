package validations

import "fmt"

// NewParticipantSegment takes the place of a participant's name in the path of the create participant page.
const NewParticipantSegment = "new-participant"

func UnreservedParticipantName(value string) error {
	if value == NewParticipantSegment {
		return fmt.Errorf("%q is reserved for the create participant page; pick another participant name", value)
	}

	return nil
}
