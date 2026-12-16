package model_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func restResponseProvider(endpoint, method, status string, bodies []model.ResourceBody) *model.UploadedResource {
	return &model.UploadedResource{Resource: model.Resource{
		Direction: model.Provides,
		Protocol:  restmodel.Protocol,
		Body:      model.Output,
		Identity:  restmodel.Identity{Endpoint: endpoint, Method: method, Status: status},
		Bodies:    bodies,
	}}
}

func restRequestProvider(endpoint, method string, bodies []model.ResourceBody) *model.UploadedResource {
	return &model.UploadedResource{Resource: model.Resource{
		Direction: model.Provides,
		Protocol:  restmodel.Protocol,
		Body:      model.Input,
		Identity:  restmodel.Identity{Endpoint: endpoint, Method: method},
		Bodies:    bodies,
	}}
}

func restResponseConsumer(provider, endpoint, method, status string, bodies []model.ResourceBody) *model.UploadedResource {
	return &model.UploadedResource{Resource: model.Resource{
		Direction:        model.Consumes,
		Protocol:         restmodel.Protocol,
		Body:             model.Output,
		Identity:         restmodel.Identity{Endpoint: endpoint, Method: method, Status: status},
		ConsumedProvider: null.StringFrom(provider),
		Bodies:           bodies,
	}}
}

func restRequestConsumer(provider, endpoint, method string, bodies []model.ResourceBody) *model.UploadedResource {
	return &model.UploadedResource{Resource: model.Resource{
		Direction:        model.Consumes,
		Protocol:         restmodel.Protocol,
		Body:             model.Input,
		Identity:         restmodel.Identity{Endpoint: endpoint, Method: method},
		ConsumedProvider: null.StringFrom(provider),
		Bodies:           bodies,
	}}
}

func newContractWithOnePetsResource(participantName string) *model.UploadedContract {
	contract := model.NewUploadedContract(0, participantName, "1", nil)
	_ = contract.AddResource(restResponseProvider("/pets", "get", "200", []model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("PetList")},
	}))
	return contract
}

func TestContract_Checksum_IsStableForEquivalentContracts(t *testing.T) {
	a := newContractWithOnePetsResource("pets-service")
	b := newContractWithOnePetsResource("pets-service")

	assert.Equal(t, a.Checksum(), b.Checksum())
}

func TestContract_Checksum_DiffersWhenResourceAdded(t *testing.T) {
	a := newContractWithOnePetsResource("pets-service")

	b := newContractWithOnePetsResource("pets-service")
	require.NoError(t, b.AddResource(restResponseProvider("/pets/*", "get", "200", []model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")},
	})))

	assert.NotEqual(t, a.Checksum(), b.Checksum())
}

func TestContract_Checksum_IsOrderIndependent(t *testing.T) {
	first := restResponseProvider("/pets", "get", "200", []model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("PetList")},
	})
	second := restResponseProvider("/pets/*", "get", "200", []model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")},
	})

	a := model.NewUploadedContract(0, "pets-service", "1", nil)
	require.NoError(t, a.AddResource(first))
	require.NoError(t, a.AddResource(second))

	b := model.NewUploadedContract(0, "pets-service", "1", nil)
	require.NoError(t, b.AddResource(second))
	require.NoError(t, b.AddResource(first))

	assert.Equal(t, a.Checksum(), b.Checksum())
}

func newOrdersContract(version string, schemaName string, bodies []model.ResourceBody) *model.UploadedContract {
	contract := model.NewUploadedContract(0, "orders-service", version, []model.ContractFile{{Source: "orders.yaml", Content: "raw " + version}})
	contract.Schemas = map[string]model.Schemas{model.YAMLNamespace: {
		schemaName: {
			"":     {Type: "object"},
			"city": {Type: "string", Optional: true},
		},
	}}
	_ = contract.AddResource(restRequestConsumer("addresses-service", "/addresses", "post", bodies))
	return contract
}

func addressBodies(schemaName string) []model.ResourceBody {
	return []model.ResourceBody{
		{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom(schemaName)},
		{Source: "b.yaml"},
		{Source: "b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom(schemaName)},
	}
}

func TestContract_Checksum_IgnoresTheVersionAndTheRawContent(t *testing.T) {
	first := newOrdersContract("1", "Address", addressBodies("Address"))
	second := newOrdersContract("2", "Address", addressBodies("Address"))

	assert.Equal(t, first.Checksum(), second.Checksum())
}

func TestContract_Checksum_IgnoresTheOrderOfTheBodies(t *testing.T) {
	bodies := addressBodies("Address")
	reversed := []model.ResourceBody{bodies[2], bodies[1], bodies[0]}

	inOrder := newOrdersContract("1", "Address", bodies)
	outOfOrder := newOrdersContract("1", "Address", reversed)

	assert.Equal(t, inOrder.Checksum(), outOfOrder.Checksum())
	for _, resource := range outOfOrder.Resources {
		assert.Equal(t, reversed, resource.Bodies)
	}
}

func TestContract_Checksum_IgnoresTheSourcesOfTheBodies(t *testing.T) {
	inTwoFiles := newOrdersContract("1", "Address", addressBodies("Address"))
	inOtherFiles := newOrdersContract("1", "Address", []model.ResourceBody{
		{Source: "orders/a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Address")},
		{Source: "orders/b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Address")},
		{Source: "orders/c.yaml"},
	})

	assert.Equal(t, inTwoFiles.Checksum(), inOtherFiles.Checksum())
}

func TestContract_Checksum_DiffersWhenABodyIsAdded(t *testing.T) {
	bodies := addressBodies("Address")

	three := newOrdersContract("1", "Address", bodies)
	two := newOrdersContract("1", "Address", bodies[:2])

	assert.NotEqual(t, three.Checksum(), two.Checksum())
}

func TestContract_Checksum_DiffersWhenASchemaIsRenamed(t *testing.T) {
	address := newOrdersContract("1", "Address", addressBodies("Address"))
	postalAddress := newOrdersContract("1", "PostalAddress", addressBodies("PostalAddress"))

	assert.NotEqual(t, address.Checksum(), postalAddress.Checksum())
}

func TestContract_Checksum_DiffersWhenABodyBecomesUndescribed(t *testing.T) {
	described := newOrdersContract("1", "Address", []model.ResourceBody{{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Address")}})
	undescribed := newOrdersContract("1", "Address", []model.ResourceBody{{Source: "a.yaml"}})

	assert.NotEqual(t, described.Checksum(), undescribed.Checksum())
}

func TestContract_Checksum_DiffersWhenAFieldChanges(t *testing.T) {
	cases := []struct {
		name  string
		field model.Field
	}{
		{name: "type", field: model.Field{Type: "integer", Optional: true}},
		{name: "optional", field: model.Field{Type: "string"}},
		{name: "nullable", field: model.Field{Type: "string", Optional: true, Nullable: true}},
		{name: "ref", field: model.Field{Ref: "City", Optional: true}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			original := newOrdersContract("1", "Address", addressBodies("Address"))
			changed := newOrdersContract("1", "Address", addressBodies("Address"))
			changed.Schemas[model.YAMLNamespace]["Address"]["city"] = testCase.field

			assert.NotEqual(t, original.Checksum(), changed.Checksum())
		})
	}
}

func TestContract_Checksum_DiffersWhenAFieldIsAdded(t *testing.T) {
	original := newOrdersContract("1", "Address", addressBodies("Address"))
	changed := newOrdersContract("1", "Address", addressBodies("Address"))
	changed.Schemas[model.YAMLNamespace]["Address"]["zip"] = model.Field{Type: "string"}

	assert.NotEqual(t, original.Checksum(), changed.Checksum())
}

func TestContract_Checksum_DiffersWhenASchemaMovesToAnotherNamespace(t *testing.T) {
	inYAML := newOrdersContract("1", "Address", addressBodies("Address"))
	inAnotherNamespace := newOrdersContract("1", "Address", addressBodies("Address"))
	inAnotherNamespace.Schemas = map[string]model.Schemas{"graphql": inAnotherNamespace.Schemas[model.YAMLNamespace]}

	assert.NotEqual(t, inYAML.Checksum(), inAnotherNamespace.Checksum())
}

type probeExtension struct {
	Graph  string `json:"graph"`
	Source string `json:"-"`
}

func TestContract_Checksum_DiffersWhenOnlyTheExtensionsDiffer(t *testing.T) {
	withoutExtensions := newOrdersContract("1", "Address", addressBodies("Address"))
	withExtension := newOrdersContract("1", "Address", addressBodies("Address"))
	withExtension.Extensions = map[string]any{"probe": probeExtension{Graph: "petstore_graph"}}
	withOtherExtension := newOrdersContract("1", "Address", addressBodies("Address"))
	withOtherExtension.Extensions = map[string]any{"probe": probeExtension{Graph: "orders_graph"}}

	assert.NotEqual(t, withoutExtensions.Checksum(), withExtension.Checksum())
	assert.NotEqual(t, withExtension.Checksum(), withOtherExtension.Checksum())
}

func TestContract_Checksum_IgnoresTheFilesAnExtensionCameFrom(t *testing.T) {
	fromOneFile := newOrdersContract("1", "Address", addressBodies("Address"))
	fromOneFile.Files = []model.ContractFile{{Source: "graph.yaml", Content: "contract: bidirekt\nprovides: {}"}}
	fromOneFile.Extensions = map[string]any{"probe": probeExtension{Graph: "petstore_graph", Source: "graph.yaml"}}
	fromAnotherFile := newOrdersContract("1", "Address", addressBodies("Address"))
	fromAnotherFile.Files = []model.ContractFile{{Source: "subgraph/federation.yaml", Content: "contract: bidirekt\nprovides: {}"}}
	fromAnotherFile.Extensions = map[string]any{"probe": probeExtension{Graph: "petstore_graph", Source: "subgraph/federation.yaml"}}

	assert.Equal(t, fromOneFile.Checksum(), fromAnotherFile.Checksum())
}

func TestContract_Checksum_NoExtensionsIsTheSameAsAnEmptyMap(t *testing.T) {
	withoutExtensions := newOrdersContract("1", "Address", addressBodies("Address"))
	withEmptyExtensions := newOrdersContract("1", "Address", addressBodies("Address"))
	withEmptyExtensions.Extensions = map[string]any{}

	assert.Equal(t, withoutExtensions.Checksum(), withEmptyExtensions.Checksum())
}

func TestContract_AddResource_RejectsAlreadyAddedHash(t *testing.T) {
	contract := newContractWithOnePetsResource("pets-service")

	err := contract.AddResource(restResponseProvider("/pets", "get", "200", []model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")},
	}))

	require.EqualError(
		t,
		err,
		"resource already added: provides GET /pets 200",
	)
	assert.Len(t, contract.Resources, 1)
}

func TestContract_AddResource_DescribesEachResourceShapeInTheInvariant(t *testing.T) {
	cases := []struct {
		name     string
		resource *model.UploadedResource
		want     string
	}{
		{
			name:     "provides response",
			resource: restResponseProvider("/pets", "get", "200", nil),
			want:     "resource already added: provides GET /pets 200",
		},
		{
			name:     "provides request",
			resource: restRequestProvider("/pets", "post", nil),
			want:     "resource already added: provides POST /pets request",
		},
		{
			name:     "consumes response",
			resource: restResponseConsumer("payments", "/invoices", "get", "200", nil),
			want:     "resource already added: consumes payments GET /invoices 200",
		},
		{
			name:     "consumes request",
			resource: restRequestConsumer("payments", "/invoices", "post", nil),
			want:     "resource already added: consumes payments POST /invoices request",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			contract := model.NewUploadedContract(0, "pets-service", "1", nil)
			require.NoError(t, contract.AddResource(testCase.resource))

			require.EqualError(t, contract.AddResource(testCase.resource), testCase.want)
		})
	}
}
