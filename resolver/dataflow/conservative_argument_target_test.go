package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestConservativeArgumentTargetRequiresPreservedIdentity prevents cross-method bindings.
func TestConservativeArgumentTargetRequiresPreservedIdentity(t *testing.T) {
	original := basetypes.ToNode{NodeKind: basetypes.KindMethod, TypeName: "*", Method: "then", Language: basetypes.LanguageTypeScript}
	normalized := original
	normalized.Name = "then"
	argument := &basetypes.Edge{To: "different", Meta: map[string]any{basetypes.MetaCalleeTarget: original.ToNodeID()}}
	call := &basetypes.Edge{To: normalized.ToNodeID()}
	require.True(t, conservativeArgumentTarget(call, argument))
	for _, mutate := range []func(*basetypes.ToNode){
		func(target *basetypes.ToNode) { target.Method = "catch" },
		func(target *basetypes.ToNode) { target.TypeName = "other" },
		func(target *basetypes.ToNode) { target.PkgName = "other" },
		func(target *basetypes.ToNode) { target.ScopeID = "foreign" },
	} {
		changed := normalized
		mutate(&changed)
		call.To = changed.ToNodeID()
		require.False(t, conservativeArgumentTarget(call, argument))
	}
	call.To = normalized.ToNodeID()
	argument.Meta = nil
	require.False(t, conservativeArgumentTarget(call, argument))
}

// TestConservativeArgumentTargetStillRequiresCallOccurrence checks ownership and site identity.
func TestConservativeArgumentTargetStillRequiresCallOccurrence(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "then", Language: basetypes.LanguageTypeScript}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, SourceFile: "flow.ts", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	argument := &basetypes.Edge{From: "callback", To: target, SourceFile: "flow.ts", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	require.Len(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil).arguments, 1)
	for _, key := range []string{basetypes.MetaCallerCallable, basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID} {
		previous := argument.Meta[key]
		argument.Meta[key] = "different"
		require.Empty(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil).arguments, key)
		argument.Meta[key] = previous
	}
}

func TestConservativeOutputModeDoesNotMaterializeCallResults(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "curl_exec", Language: basetypes.LanguagePHP}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, SourceFile: "flow.php", Line: 5, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ", basetypes.MetaCallContentMode: basetypes.CallContentModeOutput}}
	returned := &basetypes.Edge{From: target, To: "result", SourceFile: "flow.php", Line: 5, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	require.Empty(t, conservativeInvocationFacts(call, nil, []*basetypes.Edge{returned}).results)

	call.Meta[basetypes.MetaCallContentMode] = basetypes.CallContentModeReturn
	require.Len(t, conservativeInvocationFacts(call, nil, []*basetypes.Edge{returned}).results, 1)
}
