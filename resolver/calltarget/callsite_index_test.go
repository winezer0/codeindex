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

func TestDeduplicateUnresolvedCallsitesUsesSourceColumnForEveryLanguage(t *testing.T) {
	target := basetypes.ToNode{
		Name: "Box", Language: basetypes.LanguageTypeScript, NodeKind: basetypes.KindType,
		IsResolved: false, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0)),
	}.ToNodeID()
	edges := []*basetypes.Edge{
		{From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "ConstructorSites.ts", Line: 3, SourceCol: 31, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))},
		{From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "ConstructorSites.ts", Line: 3, SourceCol: 42, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))},
	}
	active, duplicates := deduplicateUnresolvedCallsites(edges)
	require.Len(t, active, 2)
	require.Empty(t, duplicates)
	require.NotEqual(t, resolvedCallsiteOf(edges[0]), resolvedCallsiteOf(edges[1]))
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
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{}}
			require.Equal(t, tt.want, isResolvedCallEdge(ctx, edge))
		})
	}
}
