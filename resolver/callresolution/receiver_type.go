package callresolution

import "github.com/winezer0/parser/basetypes"

// ReceiverTypeSource identifies the evidence selected for receiver type inference.
type ReceiverTypeSource string

const (
	// ReceiverTypeUnknown means no receiver type evidence was available.
	ReceiverTypeUnknown ReceiverTypeSource = ""
	// ReceiverTypeTypedAs means an explicit local type relation was selected.
	ReceiverTypeTypedAs ReceiverTypeSource = "typed_as"
	// ReceiverTypeConstructor means a local constructor assignment was selected.
	ReceiverTypeConstructor ReceiverTypeSource = "constructor"
	// ReceiverTypeFactory means a catalog-confirmed factory return was selected.
	ReceiverTypeFactory ReceiverTypeSource = "factory"
	// ReceiverTypeValueFlow means only bounded receiver-identity flow supplied a type.
	ReceiverTypeValueFlow ReceiverTypeSource = "value_flow"
)

// ReceiverTypeFacts lazily supplies receiver type evidence in precedence order.
type ReceiverTypeFacts interface {
	TypedAs() string
	Constructor() string
	Factory() string
	ValueFlow() string
}

// ReceiverTypeResult describes the selected receiver type and evidence source.
type ReceiverTypeResult struct {
	TypeName string
	Source   ReceiverTypeSource
}

// InferReceiverType prefers direct type and construction evidence over propagated value-flow types.
func InferReceiverType(facts ReceiverTypeFacts) ReceiverTypeResult {
	if facts == nil {
		return ReceiverTypeResult{}
	}
	if typeName := facts.TypedAs(); typeName != "" {
		return ReceiverTypeResult{TypeName: typeName, Source: ReceiverTypeTypedAs}
	}
	if typeName := facts.Constructor(); typeName != "" {
		return ReceiverTypeResult{TypeName: typeName, Source: ReceiverTypeConstructor}
	}
	if typeName := facts.Factory(); typeName != "" {
		return ReceiverTypeResult{TypeName: typeName, Source: ReceiverTypeFactory}
	}
	if typeName := facts.ValueFlow(); typeName != "" {
		return ReceiverTypeResult{TypeName: typeName, Source: ReceiverTypeValueFlow}
	}
	return ReceiverTypeResult{}
}

// InferImplicitReceiverType selects a containing method's declared or owner type.
func InferImplicitReceiverType(callerKind basetypes.NodeKind, declaredType, ownerType string) string {
	if callerKind != basetypes.KindMethod {
		return ""
	}
	if declaredType != "" {
		return declaredType
	}
	return ownerType
}
