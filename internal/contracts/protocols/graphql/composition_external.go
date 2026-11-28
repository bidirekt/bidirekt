package graphql

import (
	"fmt"
	"slices"

	"github.com/bidirekt/broker/internal/model"
	graphqlmodel "github.com/bidirekt/broker/internal/model/protocols/graphql"
)

// An @external field declares the field the subgraphs resolving it declare: the type the graph returns, or a narrower
// one where those subgraphs differ, and every argument the graph takes, of its type or a wider one.
func (this *composition) checkExternals(typeName, field string, definers, resolvers []subgraph, joined typed) {
	coordinate := typeName + "." + field
	sameEverywhere := !slices.ContainsFunc(resolvers[1:], func(member subgraph) bool {
		declared, _ := member.typedAt(typeName, field, coordinate)
		first, _ := resolvers[0].typedAt(typeName, field, coordinate)

		return !declared.same(first)
	})

	for _, member := range definers {
		if !member.marks(coordinate, graphqlmodel.ExternalDirective) {
			continue
		}

		declared, _ := member.typedAt(typeName, field, coordinate)
		if !declared.same(joined) && (sameEverywhere || !this.narrows(declared, joined)) {
			this.addError(coordinate, "EXTERNAL_TYPE_MISMATCH", fmt.Sprintf("%s marks %s @external as %s, but %s resolves it as %s",
				member.label, coordinate, declared, joinLabels(resolvers), joined), member)
		}

		this.checkExternalArguments(typeName, field, member, resolvers, joined)
	}
}

func (this *composition) checkExternalArguments(typeName, field string, member subgraph, resolvers []subgraph, joined typed) {
	schemaName := joined.levels[0].Arguments
	if schemaName == "" {
		return
	}

	for _, argument := range propertiesOf(this.schemas[schemaName]) {
		argumentCoordinate := typeName + "." + field + "(" + argument + ":)"
		taken := typed{levels: levelsAt(this.schemas[schemaName], argument), named: this.namedTypes[argumentCoordinate]}

		declared, declares := member.typedAt(argumentsSchemaName(typeName, field), argument, argumentCoordinate)
		switch {
		case !declares:
			this.addError(argumentCoordinate, "EXTERNAL_ARGUMENT_MISSING", fmt.Sprintf("%s marks %s.%s @external without its argument %s, which %s declares",
				member.label, typeName, field, argument, joinLabels(resolvers)), member)
		case !declared.same(taken) && !this.narrows(taken, declared):
			this.addError(argumentCoordinate, "EXTERNAL_ARGUMENT_TYPE_MISMATCH", fmt.Sprintf("%s marks %s.%s @external with %s as %s, but %s takes it as %s",
				member.label, typeName, field, argument, declared, joinLabels(resolvers), taken), member)
		}
	}
}

// same tells whether two types are the same GraphQL type, nullability included.
func (this typed) same(other typed) bool {
	return this.named == other.named && slices.EqualFunc(this.levels, other.levels, func(one, another model.Field) bool { return one.Nullable == another.Nullable })
}

// narrows tells whether a type is a strict subtype of another: the same lists, non-null at least where the other is,
// of the same type or a member or an implementation of it.
func (this *composition) narrows(narrower, wider typed) bool {
	if narrower.same(wider) || len(narrower.levels) != len(wider.levels) || narrower.named != wider.named && !this.isMemberOf(narrower.named, wider.named) {
		return false
	}

	for index, level := range narrower.levels {
		if level.Nullable && !wider.levels[index].Nullable {
			return false
		}
	}

	return true
}
