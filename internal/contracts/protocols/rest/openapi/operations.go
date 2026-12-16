package openapi

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/guregu/null"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
)

const extensionPrefix = "x-"

var wholeParameter = regexp.MustCompile(`^\{[^{}/]+\}$`)

func (this *conversion) addOperations() {
	paths := contract.NewResourcePath("paths")

	for _, path := range slices.Sorted(maps.Keys(this.document.Paths)) {
		if strings.HasPrefix(path, extensionPrefix) || this.document.Paths[path] == nil {
			continue
		}

		endpoint, valid := this.toEndpoint(path)
		if !valid {
			continue
		}

		item, location, found := follow(this, this.document.Paths[path], paths.Append(path), func(item *pathItem) string { return item.Ref })
		if !found {
			continue
		}

		for _, method := range rest.Methods() {
			if operation := item.operation(method.Name); operation != nil {
				this.addOperation(operation, path, endpoint, method, location.Append(method.Name))
			}
		}
	}
}

// toEndpoint rewrites each whole {parameter} segment to *; every other segment must be text a written endpoint may hold.
func (this *conversion) toEndpoint(path string) (string, bool) {
	written := rest.NormalizeEndpoint(path)
	if written == "/" {
		return written, true
	}

	segments := strings.Split(written, "/")
	for index, segment := range segments[1:] {
		if wholeParameter.MatchString(segment) {
			segments[index+1] = "*"

			continue
		}

		if segment == "" || segment == "*" || rest.CheckEndpoint("/"+segment) != nil {
			this.report(endpointSegment(this.source, path, segment))

			return "", false
		}
	}

	endpoint := strings.Join(segments, "/")
	if rest.CheckEndpoint(endpoint) != nil {
		this.report(endpointSegment(this.source, path, segments[0]))

		return "", false
	}

	return endpoint, true
}

// A resource is declared where its paths key names it, its body read where it is written.
func (this *conversion) addOperation(operation *operation, path, endpoint string, method rest.Method, location contract.ResourcePath) {
	methodName := strings.ToUpper(method.Name)
	paths := contract.NewResourcePath("paths")
	resourceLocation := paths.Append(path, method.Name)

	if method.TakesRequest && operation.RequestBody != nil {
		identity := restmodel.Identity{Endpoint: endpoint, Method: method.Name}

		body, bodyLocation, found := follow(this, operation.RequestBody, location.Append("requestBody"), func(body *requestBody) string { return body.Ref })
		if found {
			this.addBody(model.Input, identity, requestDirection, resourceLocation.Append("requestBody"), body.Content, bodyLocation, methodName+" "+path+" request")
		}
	}

	for _, status := range slices.Sorted(maps.Keys(operation.Responses)) {
		if rest.StatusCode.Check(status) != nil || operation.Responses[status] == nil {
			continue
		}

		identity := restmodel.Identity{Endpoint: endpoint, Method: method.Name, Status: status}

		answer, answerLocation, found := follow(this, operation.Responses[status], location.Append("responses", status), func(answer *response) string { return answer.Ref })
		if found {
			this.addBody(model.Output, identity, responseDirection, resourceLocation.Append("responses", status), answer.Content, answerLocation, methodName+" "+path+" "+status)
		}
	}
}

// addBody declares the resource of a body: without content it is `~`; without a JSON media type it is not carried; a body
// whose schema is not a component is named after its operation.
func (this *conversion) addBody(
	body model.BodyRole,
	identity restmodel.Identity,
	direction direction,
	resourcePath contract.ResourcePath,
	content map[string]*mediaType,
	location contract.ResourcePath,
	inlineName string,
) {
	resource := model.Resource{Direction: model.Provides, Protocol: restmodel.Protocol, Body: body, Identity: identity}

	if len(content) == 0 {
		this.declarations.Resources = append(this.declarations.Resources,
			protocol.NewResourceDeclaration(this.source, resourcePath, resource, direction.namespace, null.String{}))

		return
	}

	mediaTypeName, media, isJSON := toJSONMediaType(content)
	if !isJSON {
		return
	}

	schemaName := inlineName
	if name, isComponent := this.toComponentBody(media); isComponent {
		schemaName = name
		this.need(direction, name)
	} else {
		this.addSchema(direction, inlineName, this.toMediaTypeSchema(media, location.Append("content", mediaTypeName, "schema"), direction))
	}

	this.declarations.Resources = append(this.declarations.Resources,
		protocol.NewResourceDeclaration(this.source, resourcePath, resource, direction.namespace, null.StringFrom(schemaName)))
}

// A body whose schema is only a $ref to a component reads that component by its name.
func (this *conversion) toComponentBody(media *mediaType) (string, bool) {
	if media == nil || media.Schema == nil || media.Schema.Ref == "" || media.Schema.isNullable() {
		return "", false
	}

	name, isComponent := toComponentName(media.Schema.Ref)
	if !isComponent || this.document.Components.Schemas[name] == nil {
		return "", false
	}

	return name, true
}

func (this *conversion) toMediaTypeSchema(media *mediaType, location contract.ResourcePath, direction direction) contract.Schema {
	if media == nil || media.Schema == nil {
		return contract.Schema{Type: model.AnyType}
	}

	return this.toSchema(media.Schema, location, direction)
}

// toJSONMediaType picks application/json, else the first +json type in byte order, else */* or application/*; parameters
// are left out of the name.
func toJSONMediaType(content map[string]*mediaType) (string, *mediaType, bool) {
	names := slices.Sorted(maps.Keys(content))

	for _, isJSON := range []func(string) bool{
		func(name string) bool { return name == "application/json" },
		func(name string) bool { return strings.HasSuffix(name, "+json") },
		func(name string) bool { return name == "*/*" || name == "application/*" },
	} {
		for _, written := range names {
			name, _, _ := strings.Cut(written, ";")
			name = strings.TrimSpace(name)

			if isJSON(strings.ToLower(name)) {
				return name, content[written], true
			}
		}
	}

	return "", nil, false
}
