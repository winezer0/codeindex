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
	argument := &basetypes.Edge{To: "different", Meta: map[string]any{basetypes.MetaCalleeTarget: original.InitToNodeID()}}
	call := &basetypes.Edge{To: normalized.InitToNodeID()}
	require.True(t, conservativeArgumentTarget(call, argument))
	for _, mutate := range []func(*basetypes.ToNode){
		func(target *basetypes.ToNode) { target.Method = "catch" },
		func(target *basetypes.ToNode) { target.TypeName = "other" },
		func(target *basetypes.ToNode) { target.PkgName = "other" },
		func(target *basetypes.ToNode) { target.ScopeID = "foreign" },
	} {
		changed := normalized
		mutate(&changed)
		call.To = changed.InitToNodeID()
		require.False(t, conservativeArgumentTarget(call, argument))
	}
	call.To = normalized.InitToNodeID()
	argument.Meta = nil
	require.False(t, conservativeArgumentTarget(call, argument))
}

// TestConservativeArgumentTargetStillRequiresCallOccurrence checks ownership and site identity.
func TestConservativeArgumentTargetStillRequiresCallOccurrence(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "then", Language: basetypes.LanguageTypeScript}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, SourceFile: "flow.ts", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	argument := &basetypes.Edge{From: "callback", To: target, SourceFile: "flow.ts", Line: 5, SourceCol: 3, Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	require.Len(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil, false).arguments, 1)
	for _, key := range []string{basetypes.MetaCallerCallable, basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID} {
		previous := argument.Meta[key]
		argument.Meta[key] = "different"
		require.Empty(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil, false).arguments, key)
		argument.Meta[key] = previous
	}
}

func TestConservativeArgumentTargetBindsResolvedCallByOccurrence(t *testing.T) {
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", QualName: "fmt.Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.InitToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo}.InitToNodeID()
	call := &basetypes.Edge{From: "owner", To: resolved, SourceFile: "handler.go", Line: 8, SourceCol: 9,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	argument := &basetypes.Edge{From: "input", To: unresolved, SourceFile: "handler.go", Line: 8, SourceCol: 9,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCalleeTarget: unresolved, basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	require.Len(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil, false).arguments, 1)

	for _, key := range []string{basetypes.MetaCallerCallable, basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID} {
		previous := argument.Meta[key]
		argument.Meta[key] = "different"
		require.Empty(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil, false).arguments, key)
		argument.Meta[key] = previous
	}

	wrongTarget := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprint", QualName: "fmt.Sprint", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	call.To = wrongTarget
	require.Empty(t, conservativeInvocationFacts(call, []*basetypes.Edge{argument}, nil, false).arguments)
}

func TestConservativeOutputModeDoesNotMaterializeCallResults(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "curl_exec", Language: basetypes.LanguagePHP}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, SourceFile: "flow.php", Line: 5, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ", basetypes.MetaCallContentMode: basetypes.CallContentModeOutput}}
	returned := &basetypes.Edge{From: target, To: "result", SourceFile: "flow.php", Line: 5, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
	require.Empty(t, conservativeInvocationFacts(call, nil, []*basetypes.Edge{returned}, false).results)

	call.Meta[basetypes.MetaCallContentMode] = basetypes.CallContentModeReturn
	require.Len(t, conservativeInvocationFacts(call, nil, []*basetypes.Edge{returned}, false).results, 1)
}
