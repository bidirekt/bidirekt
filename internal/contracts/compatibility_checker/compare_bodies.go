package compatibility_checker

import (
	"slices"

	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
)

// Unknown is the break of a field only the producer declares; left empty, the reader ignores the field.
// ProvidedFields are the fields a producer gives for what it is, though it never declares them.
// DeclaredName tells whether the consumer declares the type name of a site and the provider's type has it; a site
// whose name the consumer declares is compared by the name instead of by the type alone.
type ReadingRules struct {
	ReaderIsConsumer  bool
	Missing           model.BreakingReason
	Optional          model.BreakingReason
	Nullable          model.BreakingReason
	Unknown           model.BreakingReason
	OptionalMustExist bool
	SingleToList      bool
	Widenings         []Widening
	ProvidedFields    func(producer schemagraph.Node) map[string]model.Field
	DeclaredName      func(consumer, provider schemagraph.Node) (accepted, declared bool)
}

func (this ReadingRules) providedFields(producer schemagraph.Node) map[string]model.Field {
	if this.ProvidedFields == nil {
		return nil
	}

	return this.ProvidedFields(producer)
}

func (this ReadingRules) declaredName(reader, producer schemagraph.Node) (accepted, declared bool) {
	if this.DeclaredName == nil {
		return false, false
	}

	if this.ReaderIsConsumer {
		return this.DeclaredName(reader, producer)
	}

	return this.DeclaredName(producer, reader)
}

type SchemaType struct{ Type, Scalar string }

// A Widening lets a reader take a producer type beyond the ones every protocol accepts.
type Widening struct{ Reader, Producer SchemaType }

// Optional and nullable belong to the fields a node is reached through, so each pair of them is compared once;
// the type and the children belong to the shapes the refs lead to, so each pair of shapes is compared once.
// A schema used in many places breaks once, and recursion ends.
// The provider a base has is walked along, at the same paths: a break it also has is not reported, and each pair is
// compared once per what the base has there.
type bodyComparison struct {
	checked        *model.PersistedResource
	counterpart    *model.PersistedResource
	rules          ReadingRules
	comparedSites  map[[4]string]bool
	comparedShapes map[[4]string]bool
	breaks         []ContractBreakingChange
	argumentFields []argumentField
}

// sides are both contracts at one path. The zero sides are a base that has nothing to compare there.
type sides struct{ consumer, provider schemagraph.Node }

func (this sides) comparable() bool {
	return this.consumer.Exists() && this.provider.Exists()
}

func (this sides) child(segment string) sides {
	return sides{consumer: this.consumer.Child(segment), provider: this.provider.Child(segment)}
}

func (this sides) argumentsRoot(join schemagraph.Join) sides {
	if !this.comparable() {
		return sides{}
	}

	return sides{consumer: this.consumer.ArgumentsRoot(join), provider: this.provider.ArgumentsRoot(join)}
}

type argumentField struct {
	path string
	read sides
	base sides
}

func compareBodies(
	checked *model.PersistedResource,
	counterpart *model.PersistedResource,
	rules ReadingRules,
	read, base sides,
) *bodyComparison {
	comparison := &bodyComparison{
		checked:        checked,
		counterpart:    counterpart,
		rules:          rules,
		comparedSites:  map[[4]string]bool{},
		comparedShapes: map[[4]string]bool{},
	}

	comparison.compareRead(read, base, "$")

	return comparison
}

func (this *bodyComparison) compareRead(read, base sides, path string) {
	if reader, _ := this.readerAndProducer(read); !reader.Exists() {
		return
	}

	if !read.comparable() {
		this.addNew(path, this.missing, read, base)

		return
	}

	if !base.comparable() {
		base = sides{}
	}

	sites := [4]string{read.consumer.SiteKey(), read.provider.SiteKey(), base.consumer.SiteKey(), base.provider.SiteKey()}
	if this.comparedSites[sites] {
		return
	}

	this.comparedSites[sites] = true

	if read.consumer.Arguments() != "" || read.provider.Arguments() != "" {
		this.argumentFields = append(this.argumentFields, argumentField{path: path, read: read, base: base})
	}

	readShapes, baseShapes := this.shapesRead(read), this.shapesRead(base)
	shapes := [4]string{readShapes.consumer.ShapeKey(), readShapes.provider.ShapeKey(), baseShapes.consumer.ShapeKey(), baseShapes.provider.ShapeKey()}
	compared := this.comparedShapes[shapes]

	if !this.acceptsType(readShapes) {
		// The nullable a mismatch is told by belongs to the field, so one the base has leaves its shapes to be compared.
		if !compared && !this.mismatchedAlike(read, base) {
			this.comparedShapes[shapes] = true
			this.breaks = append(this.breaks, this.toBreak(model.ReasonPropertyTypeMismatch, path, read))
		}

		return
	}

	this.addNew(path, this.optionalOrNullable, read, base)

	if compared {
		return
	}

	this.comparedShapes[shapes] = true

	// Nothing below a type the base does not accept is read there.
	if !this.acceptsType(baseShapes) {
		baseShapes = sides{}
	}

	this.compareShapes(readShapes, baseShapes, path)
}

func (this *bodyComparison) compareShapes(read, base sides, path string) {
	if reader, _ := this.readerAndProducer(read); reader.Type() == model.UnionType {
		this.compareUnionMembers(read, base, path)
		this.compareFields(read, base, path)

		return
	}

	this.addNew(path, this.missingEnumValues, read, base)
	this.compareFields(read, base, path)
	this.compareUnknown(read, base, path)
}

// addNew keeps the breaks the base does not have at the same path. What the base has there may have another name,
// so a break is told by its reason and member.
func (this *bodyComparison) addNew(path string, breaksOf func(at sides, path string) []ContractBreakingChange, read, base sides) {
	found := breaksOf(read, path)
	if len(found) == 0 {
		return
	}

	existing := breaksOf(base, path)

	for _, breakingChange := range found {
		if !slices.ContainsFunc(existing, func(old ContractBreakingChange) bool {
			return old.Reason == breakingChange.Reason && old.Details["member"] == breakingChange.Details["member"]
		}) {
			this.breaks = append(this.breaks, breakingChange)
		}
	}
}

func (this *bodyComparison) missing(at sides, path string) []ContractBreakingChange {
	reader, producer := this.readerAndProducer(at)
	if !reader.Exists() || producer.Exists() || (reader.Optional() && !this.rules.OptionalMustExist) {
		return nil
	}

	return []ContractBreakingChange{this.toBreak(this.rules.Missing, path, at)}
}

// A type the consumer already could not take is the base's break only while the provider gives the very same one: a
// mismatch on paper may work until the type changes, as a number read as an integer or a text sent to an enum.
func (this *bodyComparison) mismatchedAlike(read, base sides) bool {
	return base.comparable() && !this.acceptsType(this.shapesRead(base)) && typeToken(read.provider) == typeToken(base.provider)
}

func (this *bodyComparison) optionalOrNullable(at sides, path string) []ContractBreakingChange {
	if !at.comparable() {
		return nil
	}

	reader, producer := this.readerAndProducer(at)

	var breaks []ContractBreakingChange

	if !reader.Optional() && producer.Optional() {
		breaks = append(breaks, this.toBreak(this.rules.Optional, path, at))
	}

	if producer.Nullable() && !reader.Nullable() {
		breaks = append(breaks, this.toBreak(this.rules.Nullable, path, at))
	}

	return breaks
}

// The provider owns how a property is provided, so whichever side reads, every consumer value must be among the provider's.
func (this *bodyComparison) missingEnumValues(at sides, path string) []ContractBreakingChange {
	if at.consumer.Type() != model.EnumType || at.provider.Type() != model.EnumType {
		return nil
	}

	var breaks []ContractBreakingChange

	for _, member := range at.consumer.Members() {
		if !slices.Contains(at.provider.Members(), member) {
			breaks = append(breaks, NewMemberBreakChange(this.checked, this.counterpart, member, path, at.consumer, at.provider))
		}
	}

	return breaks
}

// The fields read on a union are the ones it declares itself, like an interface's; its members are compared apart.
func (this *bodyComparison) compareFields(read, base sides, path string) {
	reader, _ := this.readerAndProducer(read)

	for _, segment := range reader.Segments() {
		if !model.IsMemberSegment(segment) {
			this.compareRead(this.fieldAt(read, segment), this.fieldAt(base, segment), model.ChildPath(path, segment))
		}
	}
}

func (this *bodyComparison) fieldAt(at sides, segment string) sides {
	field := at.child(segment)
	if !at.comparable() {
		return field
	}

	_, producer := this.readerAndProducer(at)

	provided, isProvided := this.rules.providedFields(producer)[segment]
	if !isProvided {
		return field
	}

	if this.rules.ReaderIsConsumer {
		field.provider = producer.Provided(segment, provided)
	} else {
		field.consumer = producer.Provided(segment, provided)
	}

	return field
}

func (this *bodyComparison) compareUnknown(read, base sides, path string) {
	if this.rules.Unknown == "" {
		return
	}

	_, producer := this.readerAndProducer(read)

	for _, segment := range producer.Segments() {
		this.addNew(model.ChildPath(path, segment), this.unknown, read.child(segment), base.child(segment))
	}
}

func (this *bodyComparison) unknown(at sides, path string) []ContractBreakingChange {
	reader, producer := this.readerAndProducer(at)
	if reader.Exists() || !producer.Exists() {
		return nil
	}

	return []ContractBreakingChange{this.toBreak(this.rules.Unknown, path, at)}
}

// Like enum values, every consumer member must be among the provider's; the members both declare are read like any schema.
func (this *bodyComparison) compareUnionMembers(read, base sides, path string) {
	for _, segment := range read.consumer.Segments() {
		if !model.IsMemberSegment(segment) {
			continue
		}

		if !read.provider.Child(segment).Exists() {
			this.addNew(path, this.missingMember(segment), read, base)

			continue
		}

		this.compareRead(read.child(segment), base.child(segment), model.ChildPath(path, segment))
	}
}

func (this *bodyComparison) missingMember(segment string) func(at sides, path string) []ContractBreakingChange {
	return func(at sides, path string) []ContractBreakingChange {
		if !at.comparable() || at.provider.Child(segment).Exists() {
			return nil
		}

		return []ContractBreakingChange{
			NewMemberBreakChange(this.checked, this.counterpart, model.MemberKey(segment), path, at.consumer.Declaring(segment), at.provider),
		}
	}
}

func (this *bodyComparison) toBreak(reason model.BreakingReason, path string, at sides) ContractBreakingChange {
	return NewPropertyBreakChange(this.checked, this.counterpart, reason, path, at.consumer, at.provider)
}

// shapesRead are the sides with the reader's node that reads what the producer gives.
func (this *bodyComparison) shapesRead(at sides) sides {
	if !at.comparable() {
		return at
	}

	if this.rules.ReaderIsConsumer {
		at.consumer = shapeRead(at.consumer, at.provider, this.rules)
	} else {
		at.provider = shapeRead(at.provider, at.consumer, this.rules)
	}

	return at
}

func (this *bodyComparison) acceptsType(shapes sides) bool {
	if !shapes.comparable() {
		return false
	}

	reader, producer := this.readerAndProducer(shapes)

	return acceptsType(reader, producer, this.rules)
}

func (this *bodyComparison) readerAndProducer(at sides) (reader, producer schemagraph.Node) {
	if this.rules.ReaderIsConsumer {
		return at.consumer, at.provider
	}

	return at.provider, at.consumer
}
