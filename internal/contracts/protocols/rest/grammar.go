package rest

import (
	"fmt"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/contracts/descriptor"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
)

const (
	minStatusCode = 100
	maxStatusCode = 599
)

type method struct {
	name         string
	takesRequest bool
}

var methods = []method{
	{name: "get", takesRequest: false},
	{name: "post", takesRequest: true},
	{name: "put", takesRequest: true},
	{name: "patch", takesRequest: true},
	{name: "delete", takesRequest: false},
}

var (
	Endpoint = descriptor.Key{
		ErrorCode: "endpoint.syntax",
		Check: func(key string) error {
			return CheckEndpoint(NormalizeEndpoint(key))
		},
		Suggest: SuggestEndpoint,
	}
	StatusCode = descriptor.Key{ErrorCode: "status.out_of_range", Check: statusCodeInRange}
)

func (this Plugin) Grammar() protocol.Grammar {
	responses := descriptor.Map(StatusCode, descriptor.SchemaRef)

	operations := make(descriptor.Fields, len(methods))
	for _, method := range methods {
		operation := descriptor.Fields{"responses": responses}
		if method.takesRequest {
			operation["request"] = descriptor.SchemaRef
		}

		operations[method.name] = descriptor.Object(operation)
	}

	endpoints := descriptor.Map(Endpoint, descriptor.Object(operations))

	return protocol.Grammar{Provides: endpoints, Consumes: endpoints}
}

func statusCodeInRange(key string) error {
	status, err := strconv.ParseUint(key, 10, 0)
	if err != nil || status < minStatusCode || status > maxStatusCode || strconv.FormatUint(status, 10) != key {
		return fmt.Errorf("must be between %d and %d", minStatusCode, maxStatusCode)
	}

	return nil
}
