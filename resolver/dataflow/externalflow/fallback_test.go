package externalflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestOpaqueArgumentMayFlowToReturnUsesCompleteExactModel(t *testing.T) {
	call := &basetypes.Edge{
		To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Request",
			PkgName: "github.com/go-resty/resty/v2", Language: basetypes.LanguageGo, IsResolved: true}).ToNodeID(),
		TargetModuleClass: basetypes.ModuleDependency,
		ArgCount:          basetypes.ArityPtr(basetypes.ExactArity(1)),
	}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "url", Meta: map[string]any{basetypes.MetaArgIndex: 1}}
	response := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, To: "response", Meta: map[string]any{basetypes.MetaReturnPosition: 0}}

	require.False(t, OpaqueArgumentMayFlowToReturn(call, argument, response), "Resty Get's response content is complete and does not depend on its URL argument")

	call.To = (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Get",
		PkgName: "github.com/valyala/fasthttp", Language: basetypes.LanguageGo, IsResolved: true}).ToNodeID()
	call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(2))
	argument.Meta[basetypes.MetaArgIndex] = 1
	response.Meta[basetypes.MetaReturnPosition] = 1
	require.True(t, OpaqueArgumentMayFlowToReturn(call, argument, response), "an explicitly modeled argument-to-return dependency must remain")
}

func TestOpaqueArgumentMayFlowToReturnRetainsUnknownBoundaries(t *testing.T) {
	call := &basetypes.Edge{To: "unresolved-call", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", Meta: map[string]any{basetypes.MetaArgIndex: 1}}
	result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, To: "output", Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
	require.True(t, OpaqueArgumentMayFlowToReturn(call, argument, result))

	call.To = (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "Request",
		PkgName: "github.com/go-resty/resty/v2", Language: basetypes.LanguageGo, IsResolved: true}).ToNodeID()
	call.TargetModuleClass = basetypes.ModuleDependency
	call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
	result.Meta = map[string]any{basetypes.MetaReturnPosition: 1}
	require.True(t, OpaqueArgumentMayFlowToReturn(call, argument, result), "an unmodeled return slot must retain conservative evidence")
}
