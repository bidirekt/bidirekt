package breakreport

import (
	"cmp"
	"slices"
	"strings"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
)

// FieldBreak is the break of a field at one place. The same break of the same field at other places joins its block.
type FieldBreak struct {
	Break     model.ReportBreak
	Field     Phrase
	Text      Phrase
	Fixes     []Fix
	Direction string
	Graph     null.String
	At        Phrase
	// PlaceOrder tells a place from the others of its block and orders it among them.
	PlaceOrder []string
	// CounterpartField is how the other side names the field, empty when it has no name there.
	CounterpartField string
}

// FieldSentences say a break from each side: the report uses the ones of the side under check.
type FieldSentences struct {
	ConsumerChecked, ProviderChecked Phrase
	ConsumerFix, ProviderFix         string
}

// ToFieldBreak names the field as the side under check does, then as the other side does, and by its path when neither names it.
func (this CheckedCounterpart) ToFieldBreak(reported model.ReportBreak, path Phrase, sentences FieldSentences) FieldBreak {
	checkedField, counterpartField := reported.Details["providerField"], reported.Details["consumerField"]
	text, fixes := sentences.ProviderChecked, this.ToFixes(sentences.ProviderFix, sentences.ConsumerFix)
	if reported.Role == model.RoleConsumer {
		checkedField, counterpartField = counterpartField, checkedField
		text, fixes = sentences.ConsumerChecked, this.ToFixes(sentences.ConsumerFix, sentences.ProviderFix)
	}

	field := path
	if name := cmp.Or(checkedField, counterpartField); name != "" {
		field = Phrase{Code(name)}
	}

	return FieldBreak{Break: reported, Field: field, Text: text, Fixes: fixes, CounterpartField: counterpartField}
}

func toFieldBlocks(fieldBreaks []FieldBreak) []FieldBlock {
	ordered := slices.SortedStableFunc(slices.Values(fieldBreaks), func(a, b FieldBreak) int {
		return cmp.Or(
			slices.Compare(a.blockOrder(), b.blockOrder()),
			slices.Compare(a.PlaceOrder, b.PlaceOrder),
			strings.Compare(a.CounterpartField, b.CounterpartField),
		)
	})

	var blocks []FieldBlock
	saysThere := false
	for i, broken := range ordered {
		sameBlock := i > 0 && slices.Equal(ordered[i-1].blockOrder(), broken.blockOrder())
		if !sameBlock {
			blocks = append(blocks, FieldBlock{Field: broken.Field, Text: broken.Text, Fixes: slices.Clone(broken.Fixes), Graph: broken.Graph})
			saysThere = false
		}
		block := &blocks[len(blocks)-1]

		// A place repeated in a block shows once, with the first of its counterpart fields.
		if sameBlock && slices.Equal(ordered[i-1].PlaceOrder, broken.PlaceOrder) {
			place := &block.Places[len(block.Places)-1]
			place.Breaks = AppendDistinct(place.Breaks, broken.Break)
			continue
		}

		block.Places = append(block.Places, Place{At: broken.At, Breaks: []model.ReportBreak{broken.Break}})
		if broken.CounterpartField != "" && !saysThere {
			block.Fixes[len(block.Fixes)-1].Action += " there"
			saysThere = true
		}
	}

	return blocks
}

func (this FieldBreak) blockOrder() []string {
	details := this.Break.Details

	return []string{
		this.Field.String(),
		string(this.Break.Reason),
		details["consumerPropertyType"],
		details["providerPropertyType"],
		details["propertyType"],
		details["member"],
		this.Direction,
		string(this.Break.Role),
		this.Graph.String,
		this.Text.String(),
	}
}
