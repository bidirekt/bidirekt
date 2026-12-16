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

type Method struct {
	Name         string
	TakesRequest bool
}

func Methods() []Method {
	return []Method{
		{Name: "get", TakesRequest: false},
		{Name: "post", TakesRequest: true},
		{Name: "put", TakesRequest: true},
		{Name: "patch", TakesRequest: true},
		{Name: "delete", TakesRequest: false},
		{Name: "query", TakesRequest: true},
	}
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

	operations := descriptor.Fields{}
	for _, method := range Methods() {
		operation := descriptor.Fields{"responses": responses}
		if method.TakesRequest {
			operation["request"] = descriptor.SchemaRef
		}

		operations[method.Name] = descriptor.Object(operation)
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
