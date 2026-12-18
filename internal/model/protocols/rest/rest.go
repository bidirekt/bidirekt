package rest

import "github.com/bidirekt/bidirekt/internal/model"

const Protocol model.Protocol = "rest"

const ReportKey = "endpoints"

const RequestInteraction = "request"

const (
	EndpointKey    = "endpoint"
	MethodKey      = "method"
	InteractionKey = "interaction"
)

// The schemas an OpenAPI document declares, once for what is sent and once for what is answered: a property only read or
// only written is left out of the other.
const (
	OpenAPIRequestNamespace  = "openapi_request"
	OpenAPIResponseNamespace = "openapi_response"
)
