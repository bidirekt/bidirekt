package breakreport

import (
	"encoding/json"
	"strings"
)

type SegmentKind int

const (
	PlainSegment SegmentKind = iota
	NameSegment
	CodeSegment
)

type Segment struct {
	Text string
	Kind SegmentKind
}

func (this Segment) IsName() bool {
	return this.Kind == NameSegment
}

func (this Segment) IsCode() bool {
	return this.Kind == CodeSegment
}

func (this Segment) MarshalJSON() ([]byte, error) {
	kind := "plain"
	switch this.Kind {
	case NameSegment:
		kind = "name"
	case CodeSegment:
		kind = "code"
	}

	return json.Marshal(map[string]string{kind: this.Text})
}

type Phrase []Segment

func (this Phrase) MarshalJSON() ([]byte, error) {
	if this == nil {
		return []byte("[]"), nil
	}

	return json.Marshal([]Segment(this))
}

func (this Phrase) String() string {
	var text strings.Builder
	for _, segment := range this {
		text.WriteString(segment.Text)
	}
	return text.String()
}

func Plain(text string) Segment {
	return Segment{Text: text, Kind: PlainSegment}
}

func Name(text string) Segment {
	return Segment{Text: text, Kind: NameSegment}
}

func Code(text string) Segment {
	return Segment{Text: text, Kind: CodeSegment}
}
