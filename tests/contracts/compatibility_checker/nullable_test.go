package compatibility_checker_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/model"
	restmodel "github.com/bidirekt/bidirekt/internal/model/protocols/rest"
	"github.com/guregu/null"
	"github.com/stretchr/testify/assert"
)

const (
	avatarsConsumerName = "spa"
	avatarsProviderName = "api"
	avatarsEnvironment  = "production"
	avatarsProviderHash = "put-api-profiles"
	avatarsEndpoint     = "/profiles"
	avatarsMethod       = "put"
)

type avatarsWithoutVerdict struct{}

func (this avatarsWithoutVerdict) GetVerdict(context.Context, int64, int64) (*model.CompatibilityVerdict, bool) {
	return nil, false
}

type avatarsBreak struct {
	reason  model.BreakingReason
	role    model.BreakRole
	details map[string]string
}

func avatarsSchema(fields model.Schema) model.Schema {
	schema := model.Schema{"": {Type: "object"}}
	for path, field := range fields {
		schema[path] = field
	}

	return schema
}

func avatarsResources(
	interaction string,
	consumerSchema, providerSchema model.Schema,
) (consumer, provider model.PersistedResource) {
	body, status := model.Output, interaction
	if interaction == "request" {
		body, status = model.Input, ""
	}

	consumer = model.PersistedResource{
		Resource: model.Resource{
			ParticipantName:  avatarsConsumerName,
			Direction:        model.Consumes,
			Protocol:         restmodel.Protocol,
			Body:             body,
			Identity:         restmodel.Identity{Endpoint: avatarsEndpoint, Method: avatarsMethod, Status: status},
			ConsumedProvider: null.StringFrom(avatarsProviderName),
			Bodies:           []model.ResourceBody{{Source: "spa.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Profile")}},
		},
		ConsumerHash: null.StringFrom("spa-" + avatarsProviderHash),
		ProviderHash: avatarsProviderHash,
		Schemas:      map[string]model.Schemas{model.YAMLNamespace: model.Schemas{"Profile": consumerSchema}},
	}

	provider = model.PersistedResource{
		Resource: model.Resource{
			ParticipantName: avatarsProviderName,
			Direction:       model.Provides,
			Protocol:        restmodel.Protocol,
			Body:            body,
			Identity:        restmodel.Identity{Endpoint: avatarsEndpoint, Method: avatarsMethod, Status: status},
			Bodies:          []model.ResourceBody{{Source: "api.yaml", Namespace: model.YAMLNamespace, SchemaName: null.StringFrom("Profile")}},
		},
		ProviderHash:       avatarsProviderHash,
		Schemas:            map[string]model.Schemas{model.YAMLNamespace: model.Schemas{"Profile": providerSchema}},
		ParticipantVersion: null.StringFrom("1.0.0"),
	}

	return consumer, provider
}

func avatarsBreaksCheckedFrom(
	checked model.PersistedResource,
	counterparts model.ResourceCounterparts,
	counterpartName, interaction string,
) []avatarsBreak {
	checkedContract := &model.PersistedContract{
		ParticipantName: checked.ParticipantName,
		Version:         "2.0.0",
		Resources:       map[string]model.PersistedResource{checked.PrimaryHash(): checked},
	}

	report := compatibility_checker.NewCompatibilityChecker(avatarsWithoutVerdict{}, []compatibility_checker.ProtocolHooks{restcontracts.New()}).Check(
		context.Background(),
		checkedContract,
		model.NewEnvironment(avatarsEnvironment),
		counterparts,
	)

	var breaks []avatarsBreak
	for _, leaf := range report.Hierarchical[counterpartName].Trees[restmodel.Protocol].(restmodel.ReportTree)[avatarsEndpoint][avatarsMethod][interaction] {
		breaks = append(breaks, avatarsBreak{leaf.Reason, leaf.Role, leaf.Details})
	}

	return breaks
}

func avatarsBreakAt(
	reason model.BreakingReason,
	role model.BreakRole,
	property, propertyType string,
	declaredBy ...string,
) avatarsBreak {
	details := map[string]string{
		"property":     property,
		"consumerName": avatarsConsumerName,
		"providerName": avatarsProviderName,
		"propertyType": propertyType,
	}

	field := "Profile." + strings.TrimPrefix(property, "$.")
	for _, side := range declaredBy {
		details[side+"Field"] = field
	}

	return avatarsBreak{reason, role, details}
}

type avatarsExpectation func(role model.BreakRole) []avatarsBreak

func noAvatarsBreak(model.BreakRole) []avatarsBreak {
	return nil
}

func assertAvatarsBreaks(
	t *testing.T,
	interaction string,
	consumerSchema, providerSchema model.Schema,
	expected avatarsExpectation,
) {
	t.Helper()

	consumer, provider := avatarsResources(interaction, consumerSchema, providerSchema)

	t.Run("checked from the consumer", func(t *testing.T) {
		assert.Equal(t, expected(model.RoleConsumer), avatarsBreaksCheckedFrom(consumer, model.ResourceCounterparts{
			Providers:           map[string]model.PersistedResource{avatarsProviderHash: provider},
			RegisteredProviders: map[string]model.RegisteredProvider{avatarsProviderName: {DeployedVersion: null.StringFrom("1.0.0")}},
		}, avatarsProviderName, interaction))
	})

	t.Run("checked from the provider", func(t *testing.T) {
		assert.Equal(t, expected(model.RoleProvider), avatarsBreaksCheckedFrom(provider, model.ResourceCounterparts{
			Consumers: map[string][]model.PersistedResource{avatarsProviderHash: {consumer}},
		}, avatarsConsumerName, interaction))
	})
}

func avatarProperty(nullable bool) model.Schema {
	return avatarsSchema(model.Schema{"avatar": {Type: "string", Nullable: nullable}})
}

func TestNullableResponse_ProviderNullableConsumerNot_Breaks(t *testing.T) {
	assertAvatarsBreaks(t, "200", avatarProperty(false), avatarProperty(true),
		func(role model.BreakRole) []avatarsBreak {
			return []avatarsBreak{avatarsBreakAt(
				model.ReasonPropertyNullableInProviderNotNullableInConsumer, role, "$.avatar", "string", "consumer", "provider")}
		})
}

func TestNullableResponse_ConsumerNullableProviderNot_IsCompatible(t *testing.T) {
	assertAvatarsBreaks(t, "200", avatarProperty(true), avatarProperty(false), noAvatarsBreak)
}

func TestNullableResponse_BothNullable_IsCompatible(t *testing.T) {
	assertAvatarsBreaks(t, "200", avatarProperty(true), avatarProperty(true), noAvatarsBreak)
}

func TestNullableRequest_ConsumerNullableProviderNot_Breaks(t *testing.T) {
	assertAvatarsBreaks(t, "request", avatarProperty(true), avatarProperty(false),
		func(role model.BreakRole) []avatarsBreak {
			return []avatarsBreak{avatarsBreakAt(
				model.ReasonPropertyNullableInConsumerNotNullableInProvider, role, "$.avatar", "string", "consumer", "provider")}
		})
}

func TestNullableRequest_ProviderNullableConsumerNot_IsCompatible(t *testing.T) {
	assertAvatarsBreaks(t, "request", avatarProperty(false), avatarProperty(true), noAvatarsBreak)
}

func TestNullableRequest_BothNullable_IsCompatible(t *testing.T) {
	assertAvatarsBreaks(t, "request", avatarProperty(true), avatarProperty(true), noAvatarsBreak)
}

func TestNullable_PathMissingOnOneSide_IsNotANullabilityBreak(t *testing.T) {
	optionalAvatar := avatarsSchema(model.Schema{"avatar": {Type: "string", Optional: true, Nullable: true}})

	t.Run("response", func(t *testing.T) {
		assertAvatarsBreaks(t, "200", optionalAvatar, avatarsSchema(nil), noAvatarsBreak)
	})

	t.Run("request", func(t *testing.T) {
		assertAvatarsBreaks(t, "request", avatarsSchema(nil), optionalAvatar, noAvatarsBreak)
	})
}

func TestNullable_TypeNotAccepted_ReportsOnlyTheTypeMismatch(t *testing.T) {
	stringAvatar := avatarsSchema(model.Schema{"avatar": {Type: "string", Nullable: true}})
	integerAvatar := avatarsSchema(model.Schema{"avatar": {Type: "integer"}})

	typeMismatch := func(role model.BreakRole) []avatarsBreak {
		return []avatarsBreak{{model.ReasonPropertyTypeMismatch, role, map[string]string{
			"property":             "$.avatar",
			"consumerName":         avatarsConsumerName,
			"providerName":         avatarsProviderName,
			"consumerPropertyType": "integer",
			"providerPropertyType": "string",
			"consumerField":        "Profile.avatar",
			"providerField":        "Profile.avatar",
		}}}
	}

	t.Run("response", func(t *testing.T) {
		assertAvatarsBreaks(t, "200", integerAvatar, stringAvatar, typeMismatch)
	})

	t.Run("request", func(t *testing.T) {
		assertAvatarsBreaks(t, "request", integerAvatar, stringAvatar, typeMismatch)
	})
}

func TestNullableResponse_IsIndependentFromOptional(t *testing.T) {
	required := avatarsSchema(model.Schema{"avatar": {Type: "string"}})
	optionalAndNullable := avatarsSchema(model.Schema{"avatar": {Type: "string", Optional: true, Nullable: true}})

	assertAvatarsBreaks(t, "200", required, optionalAndNullable,
		func(role model.BreakRole) []avatarsBreak {
			return []avatarsBreak{
				avatarsBreakAt(model.ReasonPropertyNullableInProviderNotNullableInConsumer, role, "$.avatar", "string", "consumer", "provider"),
				avatarsBreakAt(model.ReasonPropertyOptionalInProviderRequiredInConsumer, role, "$.avatar", "string", "consumer", "provider"),
			}
		})
}

func TestNullableResponse_ChildrenOfANullableParent_AreComparedNormally(t *testing.T) {
	consumerManager := avatarsSchema(model.Schema{
		"manager":       {Type: "object", Nullable: true},
		"manager.name":  {Type: "string"},
		"manager.email": {Type: "string"},
	})
	providerManager := avatarsSchema(model.Schema{
		"manager":      {Type: "object", Nullable: true},
		"manager.name": {Type: "string"},
	})

	assertAvatarsBreaks(t, "200", consumerManager, providerManager,
		func(role model.BreakRole) []avatarsBreak {
			return []avatarsBreak{avatarsBreakAt(
				model.ReasonPropertyMissingInProvider, role, "$.manager.email", "string", "consumer")}
		})
}

func TestNullableRequest_ChildrenOfANullableParent_AreComparedNormally(t *testing.T) {
	consumerManager := avatarsSchema(model.Schema{
		"manager":      {Type: "object", Nullable: true},
		"manager.name": {Type: "string"},
	})
	providerManager := avatarsSchema(model.Schema{
		"manager":       {Type: "object", Nullable: true},
		"manager.name":  {Type: "string"},
		"manager.email": {Type: "string"},
	})

	assertAvatarsBreaks(t, "request", consumerManager, providerManager,
		func(role model.BreakRole) []avatarsBreak {
			return []avatarsBreak{avatarsBreakAt(
				model.ReasonPropertyMissingInConsumer, role, "$.manager.email", "string", "provider")}
		})
}
