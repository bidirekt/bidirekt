package descriptor

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/contracts/violation"
)

func List(item Node) Node {
	return listNode{item: item}
}

type listNode struct {
	item Node
}

func (this listNode) validate(value any, path string) []violation.Violation {
	if value == nil {
		return nil
	}

	sequence, isSequence := value.([]any)
	if !isSequence {
		return []violation.Violation{invalidKind(value, path, "sequence")}
	}

	var violations []violation.Violation

	for index, item := range sequence {
		violations = append(violations, this.item.validate(item, joinPath(path, strconv.Itoa(index)))...)
	}

	return violations
}

// OneOrList takes a single item or a sequence of items, for a key that usually holds one value.
func OneOrList(item Node) Node {
	return oneOrListNode{item: item}
}

type oneOrListNode struct {
	item Node
}

func (this oneOrListNode) validate(value any, path string) []violation.Violation {
	if _, isSequence := value.([]any); isSequence {
		return List(this.item).validate(value, path)
	}

	return this.item.validate(value, path)
}
