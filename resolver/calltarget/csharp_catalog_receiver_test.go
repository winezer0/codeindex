package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/csharp"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestCSharpCatalogNamespaceProof checks actual parser facts against the independent resolver gate.
func TestCSharpCatalogNamespaceProof(t *testing.T) {
	const source = `using System.Diagnostics;class User{void Run(string cmd){Process.Start(cmd);}}`
	result, err := csharp.NewCSharpExtractor().Extract("Caller.cs", []byte(source), nil)
	require.NoError(t, err)
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Run", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	var edge *basetypes.Edge
	for _, node := range result.Nodes {
		if node.Kind == basetypes.KindFile {
			node.AccessScopeState = caller.AccessScopeState
			node.AccessScopes = caller.AccessScopes
			node.ScopeID = caller.ScopeID
			node.RepoPrefix = caller.RepoPrefix
			node.ProjectID = caller.ProjectID
			node.WorkspaceID = caller.WorkspaceID
			node.InitNodeID()
			require.NoError(t, store.AddNodeContext(t.Context(), node))
		}
	}
	for _, candidate := range result.Edges {
		if candidate.Kind == basetypes.EdgeCalls {
			edge = candidate
			edge.From = caller.ID
		}
	}
	require.NotNil(t, edge)
	ctx := mustBuildResolverContext(t, t.Context(), store)
	require.True(t, csharpCatalogReceiver(ctx, edge), "meta=%v lookup=%+v", edge.Meta, lexicalLookup(ctx, edge, "Start"))
	require.False(t, csharpLexicalBlocked(ctx, edge, "Start"))
	require.False(t, lexicalBuiltinShadow(ctx, edge, "Start"))
	for _, tc := range []struct {
		name   string
		change func() func()
	}{
		{"missing caller", func() func() { delete(ctx.nodeByID, caller.ID); return func() { ctx.nodeByID[caller.ID] = caller } }},
		{"global boundary", func() func() {
			ctx.lexical.csharpGlobalBoundaries[caller.ScopeID] = true
			return func() { delete(ctx.lexical.csharpGlobalBoundaries, caller.ScopeID) }
		}},
		{"missing name", func() func() {
			value := edge.Meta[basetypes.MetaLexicalName]
			delete(edge.Meta, basetypes.MetaLexicalName)
			return func() { edge.Meta[basetypes.MetaLexicalName] = value }
		}},
		{"forged path", func() func() {
			value := edge.Meta[basetypes.MetaImportPath]
			edge.Meta[basetypes.MetaImportPath] = "Remote"
			return func() { edge.Meta[basetypes.MetaImportPath] = value }
		}},
		{"source type", func() func() {
			ctx.nodesByName["Process"] = []*basetypes.Node{{Kind: basetypes.KindType, Name: "Process", ScopeID: caller.ScopeID, Language: basetypes.LanguageCSharp, FilePath: "Other.cs"}}
			return func() { delete(ctx.nodesByName, "Process") }
		}},
		{"missing snapshot", func() func() {
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}
			value := ctx.lexical.files[key]
			delete(ctx.lexical.files, key)
			return func() { ctx.lexical.files[key] = value }
		}},
		{"incomplete snapshot", func() func() {
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}
			value := ctx.lexical.files[key]
			snapshot := *result.LexicalSnapshot
			snapshot.Complete = false
			index, err := lexical.New(&snapshot)
			require.NoError(t, err)
			ctx.lexical.files[key] = index
			return func() { ctx.lexical.files[key] = value }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restore := tc.change()
			defer restore()
			require.False(t, csharpCatalogReceiver(ctx, edge))
		})
	}
	require.False(t, csharpCatalogReceiver(nil, edge))
	require.False(t, csharpCatalogReceiver(ctx, nil))
	visible, applicable := csharpLexicalCandidate(ctx, edge, &basetypes.Node{FilePath: "Other.cs", Name: "Start", Kind: basetypes.KindMethod})
	require.True(t, applicable)
	require.False(t, visible, "namespace catalog proof must never select a source homonym")
	spec, known := builtinMethod("Process", "Start", edge)
	require.True(t, known)
	handled, err := New(store).resolveBuiltinMethod(ctx, edge, "Process", "Start", spec)
	require.NoError(t, err)
	require.True(t, handled, "edge=%+v", edge)
	require.True(t, ctx.targetIdentity(edge).IsResolved, "edge=%+v", edge)
}
