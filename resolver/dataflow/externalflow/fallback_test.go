package externalflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestOpaqueArgumentMayFlowToReturnUsesCompleteExactModel(t *testing.T) {
	owner, site, occurrence := "owner", "site", "site:occurrence"
	call := &basetypes.Edge{
		From: owner, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8, SourceCol: 5,
		To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Request",
			PkgName: "github.com/go-resty/resty/v2", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID(),
		TargetModuleClass: basetypes.ModuleDependency,
		ArgCount:          basetypes.ArityPtr(basetypes.ExactArity(1)),
		Meta:              map[string]any{basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence},
	}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "url", To: call.To, SourceFile: "main.go", Line: 8, SourceCol: 5,
		Meta: map[string]any{basetypes.MetaArgIndex: 1, basetypes.MetaCallerCallable: owner, basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}
	response := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: call.To, To: "response", SourceFile: "main.go", Line: 8, SourceCol: 5,
		Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: owner, basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}

	require.False(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, response), "a complete exact model can rule out this invocation's undeclared argument-to-return effect")
	model := modelForInvocation(Invocation{Call: call})
	require.NotNil(t, model)
	response.Meta[basetypes.MetaContentModel] = model.ID
	response.Meta[basetypes.MetaContentModelVersion] = model.Version
	response.Meta[basetypes.MetaIndependentReturn] = true
	require.False(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, response), "result annotations do not change the exact model's argument dependency contract")

	argument.Meta[basetypes.MetaOccurrenceID] = "site:other"
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, response), "a binding from another occurrence cannot inherit this call's negative dependency")
	argument.Meta[basetypes.MetaOccurrenceID] = occurrence
	response.Meta[basetypes.MetaOccurrenceID] = "site:other"
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, response), "a return binding from another occurrence cannot inherit this call's negative dependency")
	response.Meta[basetypes.MetaOccurrenceID] = occurrence

	call.To = (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Get",
		PkgName: "github.com/valyala/fasthttp", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID()
	call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(2))
	argument.To = call.To
	response.From = call.To
	argument.Meta[basetypes.MetaArgIndex] = 1
	response.Meta[basetypes.MetaReturnPosition] = 1
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, response), "an explicitly modeled argument-to-return dependency must remain")
}

func TestOpaqueArgumentMayFlowToReturnUsesCompleteReceiverModel(t *testing.T) {
	owner, site, occurrence := "owner", "site", "site:occurrence"
	call := &basetypes.Edge{
		From: owner, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8, SourceCol: 5,
		To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Client",
			PkgName: "github.com/valyala/fasthttp", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID(),
		TargetModuleClass: basetypes.ModuleDependency,
		ArgCount:          basetypes.ArityPtr(basetypes.ExactArity(2)),
		Meta:              map[string]any{basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence},
	}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "url", To: call.To, SourceFile: "main.go", Line: 8, SourceCol: 5,
		Meta: map[string]any{basetypes.MetaArgIndex: 2, basetypes.MetaCallerCallable: owner, basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}
	result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: call.To, To: "body", SourceFile: "main.go", Line: 8, SourceCol: 5,
		Meta: map[string]any{basetypes.MetaReturnPosition: 1, basetypes.MetaCallerCallable: owner, basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}

	model := modelForInvocation(Invocation{Call: call})
	require.NotNil(t, model)
	require.False(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, result), "the exact complete model excludes this URL argument from the selected return")

	argument.Meta[basetypes.MetaArgIndex] = 1
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, result), "the declared destination-buffer dependency remains possible")
}

func TestOpaqueArgumentMayFlowToReturnRetainsUnknownBoundaries(t *testing.T) {
	call := &basetypes.Edge{To: "unresolved-call", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", Meta: map[string]any{basetypes.MetaArgIndex: 1}}
	result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, To: "output", Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, result))

	call.To = (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Request",
		PkgName: "github.com/go-resty/resty/v2", Language: basetypes.LanguageGo, IsResolved: true}).InitToNodeID()
	call.TargetModuleClass = basetypes.ModuleDependency
	call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
	result.Meta = map[string]any{basetypes.MetaReturnPosition: 1}
	require.True(t, OpaqueArgumentMayFlowToReturn(call, nil, argument, result), "an unmodeled return slot must retain conservative evidence")
}
