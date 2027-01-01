package violationreport

import (
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

type ProtocolSentences interface {
	// known is false for a code of another protocol, and for details that fit no sentence of this one.
	ToSentence(refused violation.Violation) (sentence breakreport.Phrase, known bool)
	// Each schema key maps to the types it belongs to, written as given after "use it with".
	SchemaKeys() map[string][]breakreport.Phrase
}
