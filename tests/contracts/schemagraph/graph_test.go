package schemagraph_test

import (
	"testing"

	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

func graphRoot(catalog model.Schemas, schemaName string) schemagraph.Node {
	return schemagraph.New(map[string]model.Schemas{model.YAMLNamespace: catalog}).Root(
		[]model.ResourceBody{{Source: "orders.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom(schemaName)}},
		schemagraph.Senders,
	)
}

func TestRef_ChainOfRefs_ResolvesToTheLastFieldAndOrsOptionalAndNullable(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":         {Type: "object"},
			"customer": {Ref: "Customer", Optional: true},
		},
		"Customer": {"": {Ref: "Person"}},
		"Person": {
			"":     {Type: "object", Nullable: true},
			"name": {Type: "string"},
		},
	}

	customer := graphRoot(catalog, "Order").Child("customer")

	assert.True(t, customer.Exists())
	assert.Equal(t, "object", customer.Type())
	assert.True(t, customer.Optional())
	assert.True(t, customer.Nullable())
	assert.Equal(t, []string{"name"}, customer.Segments())
	assert.Equal(t, "string", customer.Child("name").Type())
}

func TestRef_WithoutFlags_LeavesTheTargetFlags(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":      {Type: "object"},
			"total": {Ref: "Money"},
		},
		"Money": {"": {Type: "float"}},
	}

	total := graphRoot(catalog, "Order").Child("total")

	assert.Equal(t, "float", total.Type())
	assert.False(t, total.Optional())
	assert.False(t, total.Nullable())
}

func TestRef_PureRefCycle_ResolvesToANodeWithoutTypeOrChildren(t *testing.T) {
	cases := map[string]model.Schemas{
		"to itself": {"Loop": {"": {Ref: "Loop"}}},
		"through another schema": {
			"Loop": {"": {Ref: "Echo"}},
			"Echo": {"": {Ref: "Loop"}},
		},
	}

	for name, catalog := range cases {
		t.Run(name, func(t *testing.T) {
			loop := graphRoot(catalog, "Loop")

			assert.True(t, loop.Exists())
			assert.Empty(t, loop.Type())
			assert.Empty(t, loop.Segments())
		})
	}
}

func TestRef_ToAnUndeclaredSchema_ResolvesToAnEmptyNode(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":      {Type: "object"},
			"ghost": {Ref: "Ghost", Nullable: true},
		},
	}

	ghost := graphRoot(catalog, "Order").Child("ghost")

	assert.True(t, ghost.Exists())
	assert.Empty(t, ghost.Type())
	assert.True(t, ghost.Nullable())
	assert.Empty(t, ghost.Segments())
}

func TestRoot_UndeclaredSchema_IsAnEmptyNode(t *testing.T) {
	root := graphRoot(model.Schemas{}, "Ghost")

	assert.True(t, root.Exists())
	assert.Empty(t, root.Type())
	assert.Empty(t, root.Segments())
}

func TestRoot_UndescribedBody_DoesNotExist(t *testing.T) {
	root := schemagraph.New(map[string]model.Schemas{}).Root([]model.ResourceBody{{Source: "files.yaml"}}, schemagraph.Readers)

	assert.False(t, root.Exists())
	assert.Empty(t, root.Type())
}

func TestChild_NotDeclared_DoesNotExist(t *testing.T) {
	catalog := model.Schemas{"Order": {"": {Type: "object"}, "id": {Type: "string"}}}

	assert.False(t, graphRoot(catalog, "Order").Child("total").Exists())
	assert.False(t, graphRoot(catalog, "Order").Child("id").Child("value").Exists())
}

func TestSegments_ListPropertiesItemsAndValuesInByteOrder(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":            {Type: "object"},
			"total":       {Type: "float"},
			"Currency":    {Type: "string"},
			"_links":      {Type: "object"},
			"_links.self": {Type: "string"},
			"items":       {Type: "array"},
			"items[]":     {Type: "object"},
			"items[].sku": {Type: "string"},
			"meta":        {Type: "map"},
			"meta{}":      {Type: "string"},
			"rows":        {Type: "array"},
			"rows[]":      {Type: "array"},
			"rows[][]":    {Type: "integer"},
		},
	}

	root := graphRoot(catalog, "Order")

	assert.Equal(t, []string{"Currency", "_links", "items", "meta", "rows", "total"}, root.Segments())
	assert.Equal(t, []string{"self"}, root.Child("_links").Segments())
	assert.Equal(t, []string{"[]"}, root.Child("items").Segments())
	assert.Equal(t, []string{"sku"}, root.Child("items").Child("[]").Segments())
	assert.Equal(t, []string{"{}"}, root.Child("meta").Segments())
	assert.Equal(t, "integer", root.Child("rows").Child("[]").Child("[]").Type())
}

func TestSegments_OfARootArrayAndARootMap(t *testing.T) {
	catalog := model.Schemas{
		"Tags": {"": {Type: "array"}, "[]": {Type: "string"}},
		"Pets": {"": {Type: "map"}, "{}": {Type: "object"}, "{}.name": {Type: "string"}},
	}

	assert.Equal(t, []string{"[]"}, graphRoot(catalog, "Tags").Segments())
	assert.Equal(t, "string", graphRoot(catalog, "Tags").Child("[]").Type())
	assert.Equal(t, []string{"{}"}, graphRoot(catalog, "Pets").Segments())
	assert.Equal(t, []string{"name"}, graphRoot(catalog, "Pets").Child("{}").Segments())
}

func TestSegments_OfARecursiveSchema_FollowTheRefBackToTheSchema(t *testing.T) {
	catalog := model.Schemas{
		"Comment": {
			"":          {Type: "object"},
			"text":      {Type: "string"},
			"replies":   {Type: "array"},
			"replies[]": {Ref: "Comment"},
		},
	}

	reply := graphRoot(catalog, "Comment").Child("replies").Child("[]")

	assert.Equal(t, "object", reply.Type())
	assert.Equal(t, []string{"replies", "text"}, reply.Segments())
	assert.Equal(t, graphRoot(catalog, "Comment").ShapeKey(), reply.ShapeKey())
	assert.NotEqual(t, graphRoot(catalog, "Comment").SiteKey(), reply.SiteKey())
}

func TestField_NamesTheSchemaAndThePathTheNodeWasReachedAt(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":            {Type: "object"},
			"billing":     {Ref: "Address"},
			"items":       {Type: "array"},
			"items[]":     {Type: "object"},
			"items[].sku": {Type: "string"},
		},
		"Address": {"": {Type: "object"}, "city": {Type: "string"}},
		"Pets":    {"": {Type: "map"}, "{}": {Type: "object"}, "{}.name": {Type: "string"}},
		"Tags":    {"": {Type: "array"}, "[]": {Type: "string"}},
	}

	order := graphRoot(catalog, "Order")

	assert.Equal(t, "Order", order.Field())
	assert.Equal(t, "Order.billing", order.Child("billing").Field())
	assert.Equal(t, "Address.city", order.Child("billing").Child("city").Field())
	assert.Equal(t, "Order.items[]", order.Child("items").Child("[]").Field())
	assert.Equal(t, "Order.items[].sku", order.Child("items").Child("[]").Child("sku").Field())
	assert.Equal(t, "Pets{}.name", graphRoot(catalog, "Pets").Child("{}").Child("name").Field())
	assert.Equal(t, "Tags[]", graphRoot(catalog, "Tags").Child("[]").Field())
	assert.Empty(t, order.Child("total").Field())
}

func TestMembers_OfAnEnumReachedThroughARef_AreTheTargetValues(t *testing.T) {
	catalog := model.Schemas{
		"Pet": {
			"":       {Type: "object"},
			"status": {Ref: "Status"},
			"name":   {Type: "string"},
		},
		"Status": {"": {Type: "enum", Members: []string{"available", "sold"}}},
	}

	pet := graphRoot(catalog, "Pet")

	assert.Equal(t, "enum", pet.Child("status").Type())
	assert.Equal(t, []string{"available", "sold"}, pet.Child("status").Members())
	assert.Equal(t, []schemagraph.Declaration{{Source: "orders.yaml", Type: "enum", Members: []string{"available", "sold"}}}, pet.Child("status").Declarations())
	assert.Nil(t, pet.Child("name").Members())
	assert.Nil(t, pet.Child("missing").Members())
}

func TestUnion_MembersDeclaredInTwoBodies_JoinIntoBothMembers(t *testing.T) {
	catalog := model.Schemas{
		"OrderA": {
			"":              {Type: "object"},
			"payment":       {Type: "union"},
			"payment(card)": {Ref: "CardPayment"},
		},
		"OrderB": {
			"":              {Type: "object"},
			"payment":       {Type: "union"},
			"payment(card)": {Ref: "CardPayment"},
			"payment(pix)":  {Ref: "PixPayment"},
		},
		"CardPayment": {"": {Type: "object"}, "number": {Type: "string"}},
		"PixPayment":  {"": {Type: "object"}, "key": {Type: "string"}},
	}

	payment := schemagraph.New(map[string]model.Schemas{model.YAMLNamespace: catalog}).Root([]model.ResourceBody{
		{Source: "a.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("OrderA")},
		{Source: "b.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("OrderB")},
	}, schemagraph.Senders).Child("payment")

	assert.Equal(t, "union", payment.Type())
	assert.Equal(t, []string{"(card)", "(pix)"}, payment.Segments())
	assert.False(t, payment.Child("(pix)").Optional())
	assert.Equal(t, "OrderA.payment(card)", payment.Child("(card)").Field())
	assert.Equal(t, "OrderB.payment(pix)", payment.Child("(pix)").Field())
	assert.Equal(t, "CardPayment.number", payment.Child("(card)").Child("number").Field())
}

func TestUnion_AtTheRoot_NamesItsMemberRightAfterTheSchema(t *testing.T) {
	catalog := model.Schemas{
		"Payment":     {"": {Type: "union"}, "(card)": {Ref: "CardPayment"}},
		"CardPayment": {"": {Type: "object"}, "number": {Type: "string"}},
	}

	assert.Equal(t, "Payment(card)", graphRoot(catalog, "Payment").Child("(card)").Field())
}

func TestNamespaces_BodiesOfOneResource_ResolveTheirSchemaAndRefsInTheirOwnNamespace(t *testing.T) {
	catalog := map[string]model.Schemas{
		model.YAMLNamespace: {
			"Pet":   {"": {Type: "object"}, "id": {Type: "string"}, "owner": {Ref: "Owner"}},
			"Owner": {"": {Type: "object"}, "name": {Type: "string"}},
		},
		"graphql": {
			"Pet":   {"": {Type: "object"}, "id": {Type: "integer"}, "owner": {Ref: "Owner"}},
			"Owner": {"": {Type: "object"}, "email": {Type: "string"}},
		},
	}

	pet := schemagraph.New(catalog).Root([]model.ResourceBody{
		{Source: "pets.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Pet")},
		{Source: "pets.graphql", Namespace: "graphql", SchemaName: null.StringFrom("Pet")},
	}, schemagraph.Readers)

	assert.Equal(t, []schemagraph.Declaration{
		{Source: "pets.yaml", Type: "string"},
		{Source: "pets.graphql", Type: "integer"},
	}, pet.Child("id").Declarations())
	assert.Equal(t, []string{"email", "name"}, pet.Child("owner").Segments())
	assert.Equal(t, []schemagraph.Declaration{{Source: "pets.yaml", Type: "string"}}, pet.Child("owner").Child("name").Declarations())
	assert.Equal(t, []schemagraph.Declaration{{Source: "pets.graphql", Type: "string"}}, pet.Child("owner").Child("email").Declarations())
}

func TestScalar_ReachedThroughARef_IsTheTargetScalar(t *testing.T) {
	catalog := model.Schemas{
		"Pet": {
			"":       {Type: "object"},
			"bornAt": {Ref: "Timestamp"},
		},
		"Timestamp": {"": {Type: "scalar", Scalar: "DateTime"}},
	}

	bornAt := graphRoot(catalog, "Pet").Child("bornAt")

	assert.Equal(t, "scalar", bornAt.Type())
	assert.Equal(t, "DateTime", bornAt.Scalar())
	assert.Equal(t, []schemagraph.Declaration{{Source: "orders.yaml", Type: "scalar", Scalar: "DateTime"}}, bornAt.Declarations())
}

func TestArguments_StayOnThePropertyThatDeclaresThem(t *testing.T) {
	catalog := model.Schemas{
		"Pet": {
			"":        {Type: "object"},
			"reviews": {Ref: "Reviews", Arguments: "ReviewsArguments"},
		},
		"Reviews":          {"": {Type: "array"}, "[]": {Type: "string"}},
		"ReviewsArguments": {"": {Type: "object"}},
	}

	reviews := graphRoot(catalog, "Pet").Child("reviews")

	assert.Equal(t, "array", reviews.Type())
	assert.Equal(t, "ReviewsArguments", reviews.Arguments())
	assert.Equal(t, []schemagraph.Declaration{{Source: "orders.yaml", Type: "array", Arguments: "ReviewsArguments"}}, reviews.Declarations())
	assert.Empty(t, reviews.Child("[]").Arguments())
}

func TestArgumentsRoot_IsTheArgumentsSchemaOfTheField(t *testing.T) {
	catalog := model.Schemas{
		"Pet": {
			"":        {Type: "object"},
			"reviews": {Ref: "Reviews", Arguments: "ReviewsArguments"},
		},
		"Reviews":          {"": {Type: "array"}, "[]": {Type: "string"}},
		"ReviewsArguments": {"": {Type: "object"}, "first": {Type: "integer", Optional: true}},
	}

	arguments := graphRoot(catalog, "Pet").Child("reviews").ArgumentsRoot(schemagraph.Senders)

	assert.Equal(t, "object", arguments.Type())
	assert.Equal(t, "ReviewsArguments", arguments.Field())
	assert.Equal(t, []string{"first"}, arguments.Segments())
	assert.True(t, arguments.Child("first").Optional())
}

func TestArgumentsRoot_OfAFieldWithoutArguments_IsAnEmptyObject(t *testing.T) {
	catalog := model.Schemas{
		"Pet": {
			"":     {Type: "object"},
			"name": {Type: "string"},
		},
	}

	arguments := graphRoot(catalog, "Pet").Child("name").ArgumentsRoot(schemagraph.Senders)

	assert.True(t, arguments.Exists())
	assert.Equal(t, "object", arguments.Type())
	assert.Empty(t, arguments.Segments())
	assert.False(t, arguments.Optional())
}

func TestField_OfAGraphNamingFields_TakesTheNameItGivesAndKeepsTheSchemaNameOfTheRest(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":      {Type: "object"},
			"total": {Type: "number"},
			"sku":   {Type: "string"},
		},
	}
	graph := schemagraph.New(map[string]model.Schemas{model.YAMLNamespace: catalog}).NamingFields(func(site schemagraph.Site) (string, bool) {
		return "order total", site.Path == "total"
	})

	order := graph.Root([]model.ResourceBody{{Source: "orders.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Order")}}, schemagraph.Readers)

	assert.Equal(t, "order total", order.Child("total").Field())
	assert.Equal(t, "Order.sku", order.Child("sku").Field())
}

func TestTypeName_OfAGraphNamingTypes_TakesTheNameItGivesAndIsUnnamedElsewhere(t *testing.T) {
	catalog := model.Schemas{
		"Order": {
			"":      {Type: "object"},
			"total": {Type: "number"},
		},
	}
	root := []model.ResourceBody{{Source: "orders.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Order")}}
	graph := schemagraph.New(map[string]model.Schemas{model.YAMLNamespace: catalog}).NamingTypes(func(node schemagraph.Node) (string, bool) {
		return "Decimal", node.Type() == "number"
	})

	order := graph.Root(root, schemagraph.Readers)
	name, named := order.Child("total").TypeName()
	assert.Equal(t, "Decimal", name)
	assert.True(t, named)

	_, named = order.TypeName()
	assert.False(t, named)

	_, named = graphRoot(catalog, "Order").Child("total").TypeName()
	assert.False(t, named)
}

func TestShapeName_IsTheSchemaTheRefsLeadToAndEmptyInsideASchema(t *testing.T) {
	catalog := model.Schemas{
		"MaybeOrder": {"": {Ref: "Order", Nullable: true}},
		"Order": {
			"":      {Type: "object"},
			"total": {Type: "number"},
		},
	}

	order := graphRoot(catalog, "MaybeOrder")

	assert.Equal(t, "Order", order.ShapeName())
	assert.Empty(t, order.Child("total").ShapeName())
}
