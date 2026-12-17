package descriptor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	"github.com/bidirekt/bidirekt/internal/model"
)

// Members is the "members" of an enum or a union: entries checks what the type lists in it, and an empty
// list or map is rejected for both.
func Members(schemaType string, entries Node) Node {
	return membersNode{schemaType: schemaType, entries: entries}
}

type membersNode struct {
	schemaType string
	entries    Node
}

func (this membersNode) validate(value any, path string) []violation.Violation {
	if isEmptyCollection(value) {
		return []violation.Violation{{
			ErrorCode: "members.empty",
			Path:      path,
			Details:   map[string]any{"type": this.schemaType},
		}}
	}

	return this.entries.validate(value, path)
}

func isEmptyCollection(value any) bool {
	switch collection := value.(type) {
	case []any:
		return len(collection) == 0
	case map[string]any:
		return len(collection) == 0
	default:
		return false
	}
}

func EnumValues() Node {
	return enumValuesNode{}
}

type enumValuesNode struct{}

func (enumValuesNode) validate(value any, path string) []violation.Violation {
	violations := List(enumValueNode{}).validate(value, path)

	sequence, _ := value.([]any)
	seen := map[string]bool{}

	for index, item := range sequence {
		text, _ := item.(string)
		if text == "" {
			continue
		}

		if seen[text] {
			violations = append(violations, violation.Violation{
				ErrorCode: "members.duplicate",
				Path:      joinPath(path, strconv.Itoa(index)),
				Details:   map[string]any{"value": text},
			})
		}

		seen[text] = true
	}

	return violations
}

type enumValueNode struct{}

func (enumValueNode) validate(value any, path string) []violation.Violation {
	if text, isText := value.(string); isText && text != "" && !strings.ContainsRune(text, 0) {
		return nil
	}

	return []violation.Violation{{ErrorCode: "members.not_text", Path: path}}
}

// UnionMembers checks each member of a union: a ref, or a primitive written inline and named after its type.
func UnionMembers(schemaType Enum) Node {
	return unionMembersNode{
		schemaType:   schemaType,
		refMember:    Object(Fields{"ref": SchemaRef}),
		inlineMember: Object(Fields{"type": schemaType}),
	}
}

type unionMembersNode struct {
	schemaType   Enum
	refMember    ObjectNode
	inlineMember ObjectNode
}

func (this unionMembersNode) validate(value any, path string) []violation.Violation {
	return validateMapping(value, path, MemberKey, func(key string, member any, memberPath string) []violation.Violation {
		if declaredType, inline := inlineType(member); inline {
			violations := this.inlineMember.validate(member, memberPath)
			if hasRef(member) {
				return violations
			}

			if refused := this.inlineMemberRefusal(key, declaredType, memberPath); refused != nil {
				violations = append(violations, *refused)
			}

			return violations
		}

		violations := this.refMember.validate(member, memberPath)

		if lacksRef(member) {
			violations = append(violations, violation.Violation{
				ErrorCode: "member.ref_required",
				Path:      memberPath,
				Details:   map[string]any{"member": key},
			})
		}

		return violations
	})
}

func hasRef(member any) bool {
	fields, _ := member.(map[string]any)
	_, written := fields["ref"]

	return written
}

func inlineType(member any) (any, bool) {
	fields, _ := member.(map[string]any)
	declaredType := fields["type"]

	return declaredType, declaredType != nil
}

// A type outside the vocabulary is already reported as an invalid type.
func (this unionMembersNode) inlineMemberRefusal(key string, declaredType any, memberPath string) *violation.Violation {
	name, isText := declaredType.(string)
	if !isText || !slices.Contains(this.schemaType.Allowed, name) {
		return nil
	}

	switch {
	case !model.IsPrimitiveType(name):
		return &violation.Violation{ErrorCode: "member.inline_not_primitive", Path: memberPath, Details: map[string]any{"member": key, "type": name}}
	case key != name:
		return &violation.Violation{ErrorCode: "member.key_not_type", Path: memberPath, Details: map[string]any{"member": key, "type": name}}
	default:
		return nil
	}
}

// A member that is not a mapping is already reported as the wrong kind.
func lacksRef(member any) bool {
	if member == nil {
		return true
	}

	fields, isMapping := member.(map[string]any)
	ref, _ := fields["ref"].(string)

	return isMapping && ref == ""
}
