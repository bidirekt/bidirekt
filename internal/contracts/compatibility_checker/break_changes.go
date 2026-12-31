package compatibility_checker

import (
	"strings"

	"github.com/bidirekt/bidirekt/internal/contracts/schemagraph"
	"github.com/bidirekt/bidirekt/internal/model"
)

type ContractBreakingChange struct {
	CheckedResource     *model.PersistedResource
	CounterpartResource *model.PersistedResource
	Reason              model.BreakingReason
	Details             map[string]string
	Role                model.BreakRole
}

func (this *ContractBreakingChange) ReportRole() model.BreakRole {
	if this.Role != "" {
		return this.Role
	}

	if this.CheckedResource.IsConsumer() {
		return model.RoleConsumer
	}

	return model.RoleProvider
}

func (this *ContractBreakingChange) refine(reason model.BreakingReason, details map[string]string, refined bool) {
	if !refined {
		return
	}

	this.Reason = reason
	this.Details = details
}

func (this *ContractBreakingChange) placeInArgumentsOf(fieldPath string) {
	argument := strings.TrimPrefix(this.Details["property"], "$.")
	if strings.HasPrefix(argument, `$["`) {
		argument = strings.TrimPrefix(argument, "$")
	}

	this.Details["argument"] = argument
	this.Details["property"] = fieldPath
}

func (this *ContractBreakingChange) IsPropertyBreak() bool {
	return this.Reason.IsPropertyBreak()
}

func (this *ContractBreakingChange) ConsumerResource() *model.PersistedResource {
	consumer, _ := consumerAndProvider(this.CheckedResource, this.CounterpartResource)

	return consumer
}

func (this *ContractBreakingChange) ConsumerName() string {
	return this.ConsumerResource().ParticipantName
}

func (this *ContractBreakingChange) ProviderName() string {
	return this.ConsumerResource().ConsumedProvider.String
}

func NewContractBreakingChange(
	checkedResource *model.PersistedResource,
	counterpartResource *model.PersistedResource,
	reason model.BreakingReason,
) ContractBreakingChange {
	return ContractBreakingChange{
		CheckedResource:     checkedResource,
		CounterpartResource: counterpartResource,
		Reason:              reason,
	}
}

func NewProviderResourceNotFound(checkedResource *model.PersistedResource) ContractBreakingChange {
	return ContractBreakingChange{
		CheckedResource: checkedResource,
		Reason:          model.ReasonProviderResourceNotFound,
	}
}

func NewProviderResourceRemovedButStillConsumed(
	removedResource *model.PersistedResource,
	consumerResource *model.PersistedResource,
) ContractBreakingChange {
	return ContractBreakingChange{
		CheckedResource:     removedResource,
		CounterpartResource: consumerResource,
		Reason:              model.ReasonProviderResourceRemovedButStillConsumed,
	}
}

// consumerNode and providerNode are where each side stands at propertyPath; either may not exist.
func NewPropertyBreakChange(
	checkedResource *model.PersistedResource,
	counterpartResource *model.PersistedResource,
	reason model.BreakingReason,
	propertyPath string,
	consumerNode, providerNode schemagraph.Node,
) ContractBreakingChange {
	details := propertyDetails(checkedResource, counterpartResource, propertyPath, consumerNode, providerNode)

	if reason == model.ReasonPropertyTypeMismatch {
		details["consumerPropertyType"] = typeToken(consumerNode)
		details["providerPropertyType"] = typeToken(providerNode)
	} else {
		typed := consumerNode
		if !consumerNode.Exists() {
			typed = providerNode
		}
		details["propertyType"] = typeToken(typed)
	}

	return ContractBreakingChange{
		CheckedResource:     checkedResource,
		CounterpartResource: counterpartResource,
		Reason:              reason,
		Details:             details,
	}
}

func NewMemberBreakChange(
	checkedResource *model.PersistedResource,
	counterpartResource *model.PersistedResource,
	member string,
	propertyPath string,
	consumerNode, providerNode schemagraph.Node,
) ContractBreakingChange {
	details := propertyDetails(checkedResource, counterpartResource, propertyPath, consumerNode, providerNode)
	details["member"] = member

	return ContractBreakingChange{
		CheckedResource:     checkedResource,
		CounterpartResource: counterpartResource,
		Reason:              model.ReasonPropertyMemberMissingInProvider,
		Details:             details,
	}
}

func propertyDetails(
	checkedResource *model.PersistedResource,
	counterpartResource *model.PersistedResource,
	propertyPath string,
	consumerNode, providerNode schemagraph.Node,
) map[string]string {
	consumerResource, _ := consumerAndProvider(checkedResource, counterpartResource)

	details := map[string]string{
		"property":     propertyPath,
		"consumerName": consumerResource.ParticipantName,
		"providerName": consumerResource.ConsumedProvider.String,
	}

	if consumerNode.Exists() {
		details["consumerField"] = consumerNode.Field()
	}

	if providerNode.Exists() {
		details["providerField"] = providerNode.Field()
	}

	return details
}

// A shape met again while rendering renders as its bare type, so a self-referencing array ends.
func typeToken(node schemagraph.Node) string {
	if name, named := node.TypeName(); named {
		return name
	}

	return typeTokenOf(node, map[string]bool{})
}

func typeTokenOf(node schemagraph.Node, rendering map[string]bool) string {
	shape := node.ShapeKey()
	if rendering[shape] {
		return node.Type()
	}

	rendering[shape] = true

	if node.Type() == model.ArrayType {
		return model.ArrayType + "<" + typeTokenOf(node.Child(model.ItemsSegment), rendering) + ">"
	}

	if node.Type() == model.MapType {
		return model.MapType + "<" + typeTokenOf(node.Child(model.ValuesSegment), rendering) + ">"
	}

	if node.Type() == model.ScalarType {
		return node.Scalar()
	}

	return node.Type()
}

func NewProviderResourceNotDeployed(consumerResource *model.PersistedResource) ContractBreakingChange {
	return ContractBreakingChange{
		CheckedResource: consumerResource,
		Reason:          model.ReasonProviderResourceNotDeployedInEnvironment,
	}
}
