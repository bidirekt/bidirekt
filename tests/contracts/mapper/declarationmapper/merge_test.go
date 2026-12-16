package declarationmapper_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/contracts/contract"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/declarationmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/mapper/fragmentmapper"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
	"github.com/goccy/go-yaml"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const listModuleJSON = `{
  "contract": "bidirekt",
  "consumes": {
    "payments": {
      "rest": {
        "/invoices": {
          "get": { "responses": { "200": "InvoiceList" } }
        }
      }
    }
  },
  "schemas": {
    "InvoiceList": {
      "type": "object",
      "properties": {
        "id":   { "type": "string" },
        "name": { "type": "string" }
      }
    }
  }
}`

const detailModuleJSON = `{
  "contract": "bidirekt",
  "consumes": {
    "payments": {
      "rest": {
        "/invoices": {
          "get": { "responses": { "200": "InvoiceDetail" } }
        }
      }
    }
  },
  "schemas": {
    "InvoiceDetail": {
      "type": "object",
      "properties": {
        "id":         { "type": "string" },
        "created_at": { "type": "string" }
      }
    }
  }
}`

const createModuleJSON = `{
  "contract": "bidirekt",
  "consumes": {
    "payments": {
      "rest": {
        "/invoices": {
          "post": { "request": "InvoiceCreate", "responses": { "201": "InvoiceCreate" } }
        }
      }
    }
  },
  "schemas": {
    "InvoiceCreate": {
      "type": "object",
      "properties": {
        "id":   { "type": "string" },
        "name": { "type": "string" }
      }
    }
  }
}`

const importModuleJSON = `{
  "contract": "bidirekt",
  "consumes": {
    "payments": {
      "rest": {
        "/invoices": {
          "post": { "request": "InvoiceImport", "responses": { "201": "InvoiceImport" } }
        }
      }
    }
  },
  "schemas": {
    "InvoiceImport": {
      "type": "object",
      "properties": {
        "id":    { "type": "string" },
        "email": { "type": "string" }
      }
    }
  }
}`

const providedPetsJSON = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": { "responses": { "200": "Pet" } }
      }
    }
  },
  "schemas": {
    "Pet": {
      "type": "object",
      "properties": { "id": { "type": "string" } }
    }
  }
}`

const providedPetsDetailJSON = `{
  "contract": "bidirekt",
  "provides": {
    "rest": {
      "/pets": {
        "get": { "responses": { "200": "PetDetail" } }
      }
    }
  },
  "schemas": {
    "PetDetail": {
      "type": "object",
      "properties": {
        "id":   { "type": "string" },
        "name": { "type": "string" }
      }
    }
  }
}`

const groupNameYAML = `contract: bidirekt
consumes:
  api:
    rest:
      /api/groups:
        post:
          request: GroupName
          responses:
            "201": GroupName
schemas:
  GroupName:
    type: object
    properties:
      name: { type: string }
`

const groupUndescribedBodyYAML = `contract: bidirekt
consumes:
  api:
    rest:
      /api/groups:
        post:
          request: ~
          responses:
            "201": ~
`

type mergedFile struct {
	source string
	raw    string
}

type fileOrder struct {
	name  string
	files []mergedFile
}

func bothFileOrders(first, second mergedFile) []fileOrder {
	return []fileOrder{
		{"given order", []mergedFile{first, second}},
		{"reversed order", []mergedFile{second, first}},
	}
}

func mergeDeclarations(t *testing.T, files ...mergedFile) protocol.Declarations {
	t.Helper()

	fragments := make([]contract.Fragment, 0, len(files))
	for _, file := range files {
		var document any
		require.NoError(t, yaml.Unmarshal([]byte(file.raw), &document))

		fragments = append(fragments, contract.Fragment{Source: file.source, Document: document})
	}

	return fragmentmapper.ToDeclarations(fragments, protocol.NewRegistry([]protocol.Protocol{restcontracts.New()}))
}

func mergeResources(t *testing.T, files ...mergedFile) []model.UploadedResource {
	t.Helper()

	return declarationmapper.ToResourceModels(mergeDeclarations(t, files...))
}

func mergeContract(t *testing.T, files ...mergedFile) *model.UploadedContract {
	t.Helper()

	declarations := mergeDeclarations(t, files...)

	uploaded := model.NewUploadedContract(0, "front_app", "1", nil)
	uploaded.Schemas = declarationmapper.ToSchemaModels(declarations)

	for _, resource := range declarationmapper.ToResourceModels(declarations) {
		require.NoError(t, uploaded.AddResource(&resource))
	}

	return uploaded
}

func mergedResource(t *testing.T, resources []model.UploadedResource, body model.BodyRole) model.UploadedResource {
	t.Helper()

	for _, resource := range resources {
		if resource.Body == body {
			return resource
		}
	}

	t.Fatalf("no %v resource was built", body)

	return model.UploadedResource{}
}

func groupsConsumer(body model.BodyRole, status string, bodies []model.ResourceBody) model.UploadedResource {
	return model.UploadedResource{Resource: model.Resource{
		Direction:        model.Consumes,
		Protocol:         restmodel.Protocol,
		Body:             body,
		Identity:         restmodel.Identity{Endpoint: "/api/groups", Method: "post", Status: status},
		ConsumedProvider: null.StringFrom("api"),
		Bodies:           bodies,
	}}
}

func TestMerge_TwoConsumerModulesReadingOneResponse_OneResourceWithABodyPerModuleInSourceOrder(t *testing.T) {
	for _, order := range bothFileOrders(mergedFile{"list.yaml", listModuleJSON}, mergedFile{"detail.yaml", detailModuleJSON}) {
		t.Run(order.name, func(t *testing.T) {
			resources := mergeResources(t, order.files...)

			require.Len(t, resources, 1)

			resource := mergedResource(t, resources, model.Output)
			assert.Equal(t, "/invoices", resource.Identity.(restmodel.Identity).Endpoint)
			assert.Equal(t, "200", resource.Identity.(restmodel.Identity).Status)
			assert.Equal(t, []model.ResourceBody{
				{Source: "detail.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceDetail")},
				{Source: "list.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceList")},
			}, resource.Bodies)
		})
	}
}

func TestMerge_TwoConsumerModulesSendingOneRequest_OneResourceWithABodyPerModuleInSourceOrder(t *testing.T) {
	for _, order := range bothFileOrders(mergedFile{"import.yaml", importModuleJSON}, mergedFile{"create.yaml", createModuleJSON}) {
		t.Run(order.name, func(t *testing.T) {
			resources := mergeResources(t, order.files...)

			require.Len(t, resources, 2)

			request := mergedResource(t, resources, model.Input)
			assert.Equal(t, []model.ResourceBody{
				{Source: "create.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceCreate")},
				{Source: "import.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceImport")},
			}, request.Bodies)
		})
	}
}

func TestMerge_UndescribedBodyInOneModule_IsABodyWithoutSchema(t *testing.T) {
	for _, order := range bothFileOrders(mergedFile{"a.yaml", groupUndescribedBodyYAML}, mergedFile{"b.yaml", groupNameYAML}) {
		t.Run(order.name, func(t *testing.T) {
			bodies := []model.ResourceBody{
				{Source: "a.yaml"},
				{Source: "b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("GroupName")},
			}

			assert.Equal(t, []model.UploadedResource{
				groupsConsumer(model.Input, "", bodies),
				groupsConsumer(model.Output, "201", bodies),
			}, mergeResources(t, order.files...))
		})
	}
}

func TestMerge_UndescribedBodyInEveryModule_BuildsResourcesWithBodiesWithoutSchema(t *testing.T) {
	resources := mergeResources(t,
		mergedFile{"a.yaml", groupUndescribedBodyYAML},
		mergedFile{"b.yaml", groupUndescribedBodyYAML},
	)

	bodies := []model.ResourceBody{{Source: "a.yaml"}, {Source: "b.yaml"}}

	assert.Equal(t, []model.UploadedResource{
		groupsConsumer(model.Input, "", bodies),
		groupsConsumer(model.Output, "201", bodies),
	}, resources)
}

func TestMerge_IdenticalDeclarationInTwoFiles_BuildsOneResourceWithBothBodies(t *testing.T) {
	resources := mergeResources(t,
		mergedFile{"a.yaml", listModuleJSON},
		mergedFile{"b.yaml", listModuleJSON},
	)

	require.Len(t, resources, 1)
	assert.Equal(t, []model.ResourceBody{
		{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceList")},
		{Source: "b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("InvoiceList")},
	}, resources[0].Bodies)
}

func TestMerge_FragmentOrderReversed_ProducesTheSameContract(t *testing.T) {
	forward := mergeContract(t,
		mergedFile{"list.yaml", listModuleJSON},
		mergedFile{"detail.yaml", detailModuleJSON},
		mergedFile{"create.yaml", createModuleJSON},
		mergedFile{"import.yaml", importModuleJSON},
	)
	backward := mergeContract(t,
		mergedFile{"import.yaml", importModuleJSON},
		mergedFile{"create.yaml", createModuleJSON},
		mergedFile{"detail.yaml", detailModuleJSON},
		mergedFile{"list.yaml", listModuleJSON},
	)

	assert.Len(t, forward.Resources, 3)
	assert.Equal(t, forward.Resources, backward.Resources)
	assert.Equal(t, forward.Schemas, backward.Schemas)
	assert.Equal(t, forward.Checksum(), backward.Checksum())
}

func TestMerge_ProvidedResourceDeclaredTwice_FirstSourceWins(t *testing.T) {
	resources := mergeResources(t,
		mergedFile{"b.yaml", providedPetsDetailJSON},
		mergedFile{"a.yaml", providedPetsJSON},
	)

	require.Len(t, resources, 1)
	assert.Equal(t, []model.ResourceBody{{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")}}, resources[0].Bodies)
}

func TestMerge_ConsumedPathsWithOneIdentity_BuildsOneResourceWithBothBodies(t *testing.T) {
	declaredAs := func(source, path string) protocol.ResourceDeclaration {
		return protocol.ResourceDeclaration{
			Source: source,
			Path:   contract.NewResourcePath(path),
			Resource: groupsConsumer(model.Output, "201", []model.ResourceBody{
				{Source: source, Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("GroupName")},
			}),
		}
	}

	resources := declarationmapper.ToResourceModels(protocol.Declarations{Resources: []protocol.ResourceDeclaration{
		declaredAs("a.yaml", "paths;/api/groups;post;responses;201"),
		declaredAs("b.yaml", "paths;/api/groups/;post;responses;201"),
	}})

	assert.Equal(t, []model.UploadedResource{
		groupsConsumer(model.Output, "201", []model.ResourceBody{
			{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("GroupName")},
			{Source: "b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("GroupName")},
		}),
	}, resources)
}
