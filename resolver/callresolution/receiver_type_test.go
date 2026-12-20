package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type receiverTypeFacts struct {
	typedAs, constructor, factory, valueFlow string
	calls                                    *[]ReceiverTypeSource
}

func (facts receiverTypeFacts) TypedAs() string {
	*facts.calls = append(*facts.calls, ReceiverTypeTypedAs)
	return facts.typedAs
}

func (facts receiverTypeFacts) Constructor() string {
	*facts.calls = append(*facts.calls, ReceiverTypeConstructor)
	return facts.constructor
}

func (facts receiverTypeFacts) Factory() string {
	*facts.calls = append(*facts.calls, ReceiverTypeFactory)
	return facts.factory
}

func (facts receiverTypeFacts) ValueFlow() string {
	*facts.calls = append(*facts.calls, ReceiverTypeValueFlow)
	return facts.valueFlow
}

// TestInferReceiverType verifies lazy evidence precedence.
func TestInferReceiverType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                                     string
		typedAs, constructor, factory, valueFlow string
		want                                     ReceiverTypeResult
		wantCalls                                []ReceiverTypeSource
	}{
		{name: "typed as", typedAs: "Declared", constructor: "Built", factory: "Factory", valueFlow: "Flow", want: ReceiverTypeResult{TypeName: "Declared", Source: ReceiverTypeTypedAs}, wantCalls: []ReceiverTypeSource{ReceiverTypeTypedAs}},
		{name: "constructor", constructor: "Built", factory: "Factory", valueFlow: "Flow", want: ReceiverTypeResult{TypeName: "Built", Source: ReceiverTypeConstructor}, wantCalls: []ReceiverTypeSource{ReceiverTypeTypedAs, ReceiverTypeConstructor}},
		{name: "factory", factory: "Factory", valueFlow: "Flow", want: ReceiverTypeResult{TypeName: "Factory", Source: ReceiverTypeFactory}, wantCalls: []ReceiverTypeSource{ReceiverTypeTypedAs, ReceiverTypeConstructor, ReceiverTypeFactory}},
		{name: "bounded value flow", valueFlow: "Flow", want: ReceiverTypeResult{TypeName: "Flow", Source: ReceiverTypeValueFlow}, wantCalls: []ReceiverTypeSource{ReceiverTypeTypedAs, ReceiverTypeConstructor, ReceiverTypeFactory, ReceiverTypeValueFlow}},
		{name: "missing", wantCalls: []ReceiverTypeSource{ReceiverTypeTypedAs, ReceiverTypeConstructor, ReceiverTypeFactory, ReceiverTypeValueFlow}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := []ReceiverTypeSource{}
			got := InferReceiverType(receiverTypeFacts{typedAs: test.typedAs, constructor: test.constructor, factory: test.factory, valueFlow: test.valueFlow, calls: &calls})
			if got != test.want || !equalReceiverSources(calls, test.wantCalls) {
				t.Fatalf("InferReceiverType() = %#v calls %v, want %#v calls %v", got, calls, test.want, test.wantCalls)
			}
		})
	}
	if got := InferReceiverType(nil); got != (ReceiverTypeResult{}) {
		t.Fatalf("InferReceiverType(nil) = %#v", got)
	}
}

// TestInferImplicitReceiverType verifies caller-kind and declared-type precedence.
func TestInferImplicitReceiverType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                          string
		kind                          basetypes.NodeKind
		declaredType, ownerType, want string
	}{
		{name: "non method", kind: basetypes.KindFunction, declaredType: "Declared", ownerType: "Owner"},
		{name: "declared", kind: basetypes.KindMethod, declaredType: "Declared", ownerType: "Owner", want: "Declared"},
		{name: "owner", kind: basetypes.KindMethod, ownerType: "Owner", want: "Owner"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := InferImplicitReceiverType(test.kind, test.declaredType, test.ownerType); got != test.want {
				t.Fatalf("InferImplicitReceiverType() = %q, want %q", got, test.want)
			}
		})
	}
}

// equalReceiverSources compares ordered inference probes.
func equalReceiverSources(left, right []ReceiverTypeSource) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
