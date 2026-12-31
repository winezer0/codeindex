package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildCallsiteIndex(t *testing.T) {
	edges := []*basetypes.Edge{
		{Kind: basetypes.EdgeCalls, SourceFile: "pkg\\main.go", Line: 12},
		{Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go", Line: 12},
		{Kind: basetypes.EdgeArgOf, SourceFile: "pkg/main.go", Line: 12},
	}
	index := buildCallsiteIndex(edges)
	require.Len(t, index, 1)
	require.Len(t, index[callsiteKey{file: "pkg/main.go", line: 12}], 2)
}

// TestStrongCallsiteEvidencePreservesLinePolicy checks live provenance and exact file identity.
func TestStrongCallsiteEvidencePreservesLinePolicy(t *testing.T) {
	for _, tc := range []struct {
		name, file, origin string
		line, column       int
		want               bool
	}{
		{"different column remains evidence", "pkg/main.go", basetypes.OriginASTResolved, 12, 30, true},
		{"text only", "pkg/main.go", basetypes.OriginTextMatched, 12, 2, false},
		{"other line", "pkg/main.go", basetypes.OriginASTResolved, 13, 2, false},
		{"canonical collision retains raw identity", "pkg\\main.go", basetypes.OriginASTResolved, 12, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: tc.file, Line: tc.line, SourceCol: tc.column, Origin: tc.origin}
			arg := &basetypes.Edge{Kind: basetypes.EdgeArgOf, SourceFile: "pkg/main.go", Line: 12, SourceCol: 2, Origin: basetypes.OriginTextMatched}
			ctx := &ResolverContext{edges: []*basetypes.Edge{call, arg}, callsBySite: buildCallsiteIndex([]*basetypes.Edge{call, arg})}
			require.Equal(t, tc.want, hasStrongCallsiteEvidence(ctx, arg))
			require.False(t, hasStrongCallsiteEvidence(ctx, call))
			call.Origin = basetypes.OriginTextMatched
			require.False(t, hasStrongCallsiteEvidence(ctx, arg))
		})
	}
	require.False(t, hasStrongCallsiteEvidence(nil, &basetypes.Edge{}))
	require.False(t, hasStrongCallsiteEvidence(&ResolverContext{}, nil))
}

// TestCallsiteCallsUsesSourceColumn verifies nested same-line calls remain isolated.
func TestCallsiteCallsUsesSourceColumn(t *testing.T) {
	outer := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go", Line: 12, SourceCol: 2}
	inner := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go", Line: 12, SourceCol: 14}
	legacy := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go", Line: 12}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{outer, inner, legacy})}

	matched := ctx.callsiteCalls(&basetypes.Edge{SourceFile: "pkg/main.go", Line: 12, SourceCol: 14})
	require.Equal(t, []*basetypes.Edge{inner}, matched)
	require.Equal(t, []*basetypes.Edge{legacy}, ctx.callsiteCalls(&basetypes.Edge{SourceFile: "pkg/main.go", Line: 12, SourceCol: 22}))
}

// TestCallsiteCallsPrefersExactInvocationOccurrence binds shared-position facts to one actual call.
func TestCallsiteCallsPrefersExactInvocationOccurrence(t *testing.T) {
	first := &basetypes.Edge{From: "owner", To: "then", Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.ts", Line: 12, SourceCol: 2,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "site:first"}}
	second := &basetypes.Edge{From: "owner", To: "then", Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.ts", Line: 12, SourceCol: 2,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "site:second"}}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{first, second})}

	binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "pkg/main.ts", Line: 12, SourceCol: 2,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "site:second"}}
	require.Equal(t, []*basetypes.Edge{second}, ctx.callsiteCalls(binding))

	binding.Meta[basetypes.MetaOccurrenceID] = "site:missing"
	require.Empty(t, ctx.callsiteCalls(binding), "an exact but missing occurrence must not fall back to a sibling call")
}

func TestDeduplicateUnresolvedCallsitesUsesSourceColumnForEveryLanguage(t *testing.T) {
	target := basetypes.ToNode{
		Name: "Box", Language: basetypes.LanguageTypeScript, NodeKind: basetypes.KindType,
		IsResolved: false, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0)),
	}.InitToNodeID()
	edges := []*basetypes.Edge{
		{From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "ConstructorSites.ts", Line: 3, SourceCol: 31, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))},
		{From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "ConstructorSites.ts", Line: 3, SourceCol: 42, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))},
	}
	active, duplicates := deduplicateUnresolvedCallsites(edges)
	require.Len(t, active, 2)
	require.Empty(t, duplicates)
	require.NotEqual(t, resolvedCallsiteOf(edges[0]), resolvedCallsiteOf(edges[1]))
}

// TestDeduplicateUnresolvedCallsitesPreservesNestedOccurrences protects chained calls sharing one source column.
func TestDeduplicateUnresolvedCallsitesPreservesNestedOccurrences(t *testing.T) {
	target := basetypes.ToNode{Name: "then", Language: basetypes.LanguageTypeScript, NodeKind: basetypes.KindMethod,
		IsResolved: false, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))}.InitToNodeID()
	makeCall := func(occurrence string) *basetypes.Edge {
		return &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.ts", Line: 12, SourceCol: 2,
			ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)), Meta: map[string]any{
				basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: occurrence,
				basetypes.MetaReceiverType: "Promise",
			}}
	}
	first, second := makeCall("site:first"), makeCall("site:second")
	active, duplicates := deduplicateUnresolvedCallsites([]*basetypes.Edge{first, second, makeCall("site:first")})
	require.Equal(t, []*basetypes.Edge{first, second}, active)
	require.Equal(t, []basetypes.EdgeKey{basetypes.EdgeKeyOf(makeCall("site:first"))}, duplicates)
}

// TestResolvedCallsiteIdentityPreservesNestedOccurrences matches persisted call-edge identity.
func TestResolvedCallsiteIdentityPreservesNestedOccurrences(t *testing.T) {
	makeCall := func(occurrence string) *basetypes.Edge {
		return &basetypes.Edge{From: "owner", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.rs", Line: 12, SourceCol: 2,
			Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: occurrence}}
	}

	first, second := makeCall("site:first"), makeCall("site:second")
	require.NotEqual(t, basetypes.EdgeKeyOf(first), basetypes.EdgeKeyOf(second))
	require.NotEqual(t, resolvedCallsiteOf(first), resolvedCallsiteOf(second), "different AST calls are not duplicate relations")
	require.Equal(t, resolvedCallsiteOf(first), resolvedCallsiteOf(makeCall("site:first")), "the same AST occurrence remains idempotent")
}

// TestIsResolvedCallEdgeRejectsConflictingReceiver verifies stale parser targets are re-resolved.
func TestIsResolvedCallEdgeRejectsConflictingReceiver(t *testing.T) {
	tests := []struct {
		name         string
		targetType   string
		receiverType string
		want         bool
	}{
		{name: "matching receiver", targetType: "UploadService", receiverType: "UploadService", want: true},
		{name: "conflicting receiver", targetType: "UploadController", receiverType: "UploadService", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := &basetypes.Node{Kind: basetypes.KindMethod, Name: "upload", TypeName: tt.targetType}
			target.InitNodeID()
			edge := &basetypes.Edge{
				From: "caller", To: target.ID, Kind: basetypes.EdgeCalls,
				Meta: receiverTypeMeta(tt.receiverType),
			}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{target.ID: target}}
			require.Equal(t, tt.want, isResolvedCallEdge(ctx, edge))
		})
	}
}
