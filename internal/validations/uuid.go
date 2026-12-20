package validations

import (
	"errors"
	"strings"
)

const (
	uuidLength   = 36
	lowercaseHex = "0123456789abcdef"
)

var errUUIDInvalid = errors.New("must be a lowercase hyphenated UUID")

func UUID(value string) error {
	if len(value) != uuidLength {
		return errUUIDInvalid
	}

	for index, character := range value {
		switch index {
		case 8, 13, 18, 23:
			if character != '-' {
				return errUUIDInvalid
			}
		default:
			if !strings.ContainsRune(lowercaseHex, character) {
				return errUUIDInvalid
			}
		}
	}

	return nil
}
