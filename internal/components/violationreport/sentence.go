package violationreport

import (
	"slices"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

// Sentence drops the empty segments and merges the plain ones that touch.
func Sentence(segments ...breakreport.Segment) breakreport.Phrase {
	var sentence breakreport.Phrase
	for _, segment := range segments {
		last := len(sentence) - 1

		switch {
		case segment.Text == "":
			continue
		case last >= 0 && segment.Kind == breakreport.PlainSegment && sentence[last].Kind == breakreport.PlainSegment:
			sentence[last].Text += segment.Text
		default:
			sentence = append(sentence, segment)
		}
	}

	return sentence
}

// Explained leaves the headline alone when the explanation is empty.
func Explained(headline breakreport.Phrase, explanation ...breakreport.Segment) breakreport.Phrase {
	written := Sentence(explanation...)
	if len(written) == 0 {
		return headline
	}

	return Sentence(slices.Concat(headline, breakreport.Phrase{breakreport.Plain(", ")}, written)...)
}

// Quoted never escapes: the reader sees the text exactly as declared.
func Quoted(text string) breakreport.Segment {
	return breakreport.Code(`"` + text + `"`)
}

func Escaped(text string) breakreport.Segment {
	return breakreport.Code(strconv.Quote(text))
}

// At leaves out of the location the entry the sentence already names.
func At(path, entry string) breakreport.Segment {
	if path == entry {
		return breakreport.Plain("")
	}

	location := strings.ReplaceAll(strings.TrimSuffix(path, ";"+entry), ";", " ")
	if location == "" {
		return breakreport.Plain("")
	}

	return breakreport.Plain(" at " + location)
}

func MembersOwnerAt(path, entry string) breakreport.Segment {
	return At(strings.TrimSuffix(path, ";members;"+entry), "")
}

func Detail(refused violation.Violation, key string) string {
	text, _ := refused.Details[key].(string)

	return text
}

func ListDetail(refused violation.Violation, key string) []string {
	list, _ := refused.Details[key].([]string)

	return list
}
