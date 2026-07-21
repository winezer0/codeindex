package resolver

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveExternalImportAliasDoesNotBindLocalName 验证外部别名不会误绑本地同名函数。
func TestResolveExternalImportAliasDoesNotBindLocalName(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "main.ts"}
	local := &basetypes.Node{ID: "local-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "local.ts"}
	store.AddNode(caller)
	store.AddNode(local)
	store.AddEdge(&basetypes.Edge{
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
	store.AddEdge(call)
	imported, ok := buildResolverContext(store).importedSymbol("main.ts", "runService")
	require.True(t, ok)
	require.Equal(t, "external-sdk", imported.importPath)

	resolved := New(store).ResolveAll()

	require.Greater(t, resolved, 0)
	resolvedCall := store.GetOutEdges(caller.ID)[1]
	require.NotEqual(t, local.ID, resolvedCall.To)
	require.Equal(t, basetypes.SourceDep, resolvedCall.Source)
	target := basetypes.ParseUnifiedNodeID(resolvedCall.To)
	require.True(t, target.IsResolved, "target=%s parsed=%+v", resolvedCall.To, target)
	require.Equal(t, "external-sdk", target.PkgName)
	require.Equal(t, "execute", target.Name)
}
