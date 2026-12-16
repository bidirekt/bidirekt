package openapi

import (
	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/violation"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

// direction is the side a body travels: a schema is converted once for each, without what only the other side sees.
// An inheritance base declares its properties only where it is read as an object: in a request the provider reads the
// member a consumer sends.
type direction struct {
	namespace              string
	leavesOut              func(property *schema) bool
	declaresBaseProperties bool
}

var (
	requestDirection = direction{
		namespace: restmodel.OpenAPIRequestNamespace,
		leavesOut: func(property *schema) bool { return property.ReadOnly },
	}
	responseDirection = direction{
		namespace:              restmodel.OpenAPIResponseNamespace,
		leavesOut:              func(property *schema) bool { return property.WriteOnly },
		declaresBaseProperties: true,
	}
)

type component struct {
	direction direction
	name      string
}

// conversion turns one document into declarations. Locations are where a thing is written in the document, the path of
// its keys, so a $ref moves them to its target.
type conversion struct {
	source       string
	document     *document
	declarations protocol.Declarations
	violations   []violation.Violation
	reported     map[[3]string]bool
	queued       map[[2]string]bool
	queue        []component
	children     map[string][]child
	inlining     map[contract.ResourcePath]bool
	merging      map[contract.ResourcePath]bool
}

func toDeclarations(source string, openapi *document) (protocol.Declarations, []violation.Violation) {
	conversion := &conversion{
		source:   source,
		document: openapi,
		reported: map[[3]string]bool{},
		queued:   map[[2]string]bool{},
		children: map[string][]child{},
		inlining: map[contract.ResourcePath]bool{},
		merging:  map[contract.ResourcePath]bool{},
	}

	conversion.addOperations()

	for len(conversion.queue) > 0 {
		next := conversion.queue[0]
		conversion.queue = conversion.queue[1:]
		conversion.addSchema(next.direction, next.name, conversion.toComponentSchema(next.name, next.direction))
	}

	return conversion.declarations, conversion.violations
}

// A component reached through several paths is converted once per direction, so its problems are reported once; one
// location may hold a problem per property.
func (this *conversion) report(refusal violation.Violation) {
	property, _ := refusal.Details["property"].(string)
	key := [3]string{refusal.ErrorCode, refusal.Path, property}
	if this.reported[key] {
		return
	}

	this.reported[key] = true
	this.violations = append(this.violations, refusal)
}

func (this *conversion) addSchema(direction direction, name string, schema contract.Schema) {
	this.declarations.Schemas = append(this.declarations.Schemas, protocol.SchemaDeclaration{
		Source:    this.source,
		Namespace: direction.namespace,
		Name:      name,
		Schema:    schema,
	})
}

// need declares the component in the direction once a schema refers to it, so only the schemas a body reaches are kept.
func (this *conversion) need(direction direction, name string) {
	key := [2]string{direction.namespace, name}
	if this.queued[key] {
		return
	}

	this.queued[key] = true
	this.queue = append(this.queue, component{direction: direction, name: name})
}

func (this *conversion) resolve(ref string, location contract.ResourcePath) (node any, target contract.ResourcePath, found bool) {
	if isExternal(ref) {
		this.report(refExternal(this.source, location, ref))

		return nil, "", false
	}

	segments, isLocal := toPointerSegments(ref)
	if isLocal {
		node, found = this.document.lookup(segments)
	}

	if !found {
		this.report(refUnresolved(this.source, location, ref))

		return nil, "", false
	}

	root := contract.NewResourcePath("")

	return node, root.Append(segments...), true
}

func resolveAs[T any](this *conversion, ref string, location contract.ResourcePath) (*T, contract.ResourcePath, bool) {
	node, target, found := this.resolve(ref, location)
	if !found {
		return nil, "", false
	}

	typed, isExpected := node.(*T)
	if !isExpected {
		this.report(refUnresolved(this.source, location, ref))

		return nil, "", false
	}

	return typed, target, true
}

// follow resolves an object written as a $ref until it reaches one written in full; a chain back to itself points to nothing.
func follow[T any](this *conversion, node *T, location contract.ResourcePath, refOf func(*T) string) (*T, contract.ResourcePath, bool) {
	followed := map[string]bool{}

	for ref := refOf(node); ref != ""; ref = refOf(node) {
		if followed[ref] {
			this.report(refUnresolved(this.source, location, ref))

			return nil, "", false
		}

		followed[ref] = true

		var found bool
		if node, location, found = resolveAs[T](this, ref, location); !found {
			return nil, "", false
		}
	}

	return node, location, true
}
