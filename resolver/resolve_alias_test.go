package resolver

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveExternalImportAliasRemainsBoundary verifies that external aliases do not bind to local same-name functions.
func TestResolveExternalImportAliasDoesNotBindLocalName(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "main.ts"}
	local := &basetypes.Node{ID: "local-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "local.ts"}
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), local)
	store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: caller.ID, To: "external-module", Kind: basetypes.EdgeImports,
		SourceFile: "main.ts", Source: basetypes.SourceDep, Alias: "runService",
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "external-sdk",
		},
	})
	callTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "runService",
		Language: basetypes.LanguageTypeScript, IsResolved: false,
	}
	call := basetypes.MakeEdge(caller.ID, callTarget, basetypes.EdgeCalls, "main.ts", 2)
	store.AddEdgeContext(context.Background(), call)
	ctx := mustBuildResolverContext(t, context.Background(), store)
	imported, ok := ctx.importedSymbol("main.ts", "runService")
	require.True(t, ok)
	require.Equal(t, "external-sdk", imported.importPath)
	require.Equal(t, basetypes.SourceDep, imported.source)
	var resolvedCall *basetypes.Edge
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), store, caller.ID) {
		if edge.Kind == basetypes.EdgeCalls {
			resolvedCall = edge
			break
		}
	}
	require.NotNil(t, resolvedCall)
	require.True(t, mustResolveEdge(t, New(store), ctx, resolvedCall))
	require.NotEqual(t, local.ID, resolvedCall.To)
	require.Equal(t, basetypes.SourceDep, resolvedCall.Source)
	target := basetypes.ParseUnifiedNodeID(resolvedCall.To)
	require.False(t, target.IsResolved, "target=%s parsed=%+v", resolvedCall.To, target)
	require.Equal(t, "external-sdk", target.PkgName)
	require.Equal(t, "execute", target.Name)
}

// TestResolveLocalImportAliasByPath verifies that local module aliases precisely locate same-name symbols via import path.
func TestResolveLocalImportAliasByPath(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/Main.kt"}
	wanted := &basetypes.Node{ID: "alpha-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "alpha/Service.kt"}
	decoy := &basetypes.Node{ID: "beta-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "beta/Service.kt"}
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), wanted)
	store.AddNodeContext(context.Background(), decoy)
	store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: caller.ID, To: "alpha-module", Kind: basetypes.EdgeImports,
		SourceFile: "app/Main.kt", Source: basetypes.SourceLocal, Alias: "runService",
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "alpha",
		},
	})
	callTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "runService",
		Language: basetypes.LanguageKotlin, IsResolved: false,
	}
	call := basetypes.MakeEdge(caller.ID, callTarget, basetypes.EdgeCalls, "app/Main.kt", 2)
	store.AddEdgeContext(context.Background(), call)

	ctx := mustBuildResolverContext(t, context.Background(), store)
	require.True(t, mustResolveEdge(t, New(store), ctx, call))
	require.Equal(t, wanted.ID, call.To)
	require.NotEqual(t, decoy.ID, call.To)
	require.False(t, basetypes.IsExternalSource(call.Source))
	require.Equal(t, basetypes.OriginASTResolved, call.Origin)
}

// TestUniqueImportPathCandidate verifies exact directory matching and ambiguity rejection rules.
func TestUniqueImportPathCandidate(t *testing.T) {
	exact := &basetypes.Node{ID: "exact", Kind: basetypes.KindFunction, FilePath: "src/alpha/Worker.kt"}
	baseAlpha := &basetypes.Node{ID: "base-alpha", Kind: basetypes.KindFunction, FilePath: "alpha/Service.kt"}
	baseBeta := &basetypes.Node{ID: "base-beta", Kind: basetypes.KindFunction, FilePath: "beta/Service.kt"}
	partial := &basetypes.Node{ID: "partial", Kind: basetypes.KindFunction, FilePath: "src/notalpha/Worker.kt"}
	tests := []struct {
		name       string
		candidates []*basetypes.Node
		importPath string
		wantID     string
	}{
		{name: "exact directory", candidates: []*basetypes.Node{partial, exact}, importPath: "alpha", wantID: exact.ID},
		{name: "exact module file", candidates: []*basetypes.Node{baseAlpha}, importPath: "alpha/Service", wantID: baseAlpha.ID},
		{name: "basename fallback rejected", candidates: []*basetypes.Node{baseAlpha}, importPath: "Service"},
		{name: "ambiguous basename", candidates: []*basetypes.Node{baseAlpha, baseBeta}, importPath: "Service"},
		{name: "partial directory rejected", candidates: []*basetypes.Node{partial}, importPath: "alpha"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := uniqueImportPathCandidate(test.candidates, test.importPath)
			if test.wantID == "" {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.Equal(t, test.wantID, got.ID)
		})
	}
}
