package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogCallableBoundaries checks exact functions, factories, methods and rejected arities.
func TestCatalogCallableBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, pkg, symbol, receiver string
		kind                        basetypes.NodeKind
		arity                       int
		want                        bool
	}{
		{"function", "fmt", "Sprintf", "", basetypes.KindFunction, 1, true},
		{"function arity", "fmt", "Sprintf", "", basetypes.KindFunction, 0, false},
		{"factory", "os", "Open", "", basetypes.KindFunction, 1, true},
		{"factory arity", "os", "Open", "", basetypes.KindFunction, 0, false},
		{"method", "os", "Read", "File", basetypes.KindMethod, 1, true},
		{"method arity", "os", "Read", "File", basetypes.KindMethod, 0, false},
		{"missing receiver", "os", "Read", "", basetypes.KindMethod, 1, false},
		{"unknown", "fmt", "NotCatalogued", "", basetypes.KindFunction, 1, false},
		{"non callable", "fmt", "Sprintf", "", basetypes.KindField, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			arity := basetypes.ExactArity(tc.arity)
			target := basetypes.ToNode{NodeKind: tc.kind, Name: tc.symbol, TypeName: tc.receiver, Language: basetypes.LanguageGo, ArgCount: &arity}
			edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, ArgCount: &arity, ResolutionEvidence: basetypes.EvidenceExplicitImport}
			originalTarget := edge.To
			resolver := New(store)
			resolver.SetStdlibCallableFallbackEnabled(false)
			got, err := resolver.resolveCatalogImportedCallable(ctx, edge, target, importedSymbol{importPath: tc.pkg, name: tc.symbol, moduleClass: basetypes.ModuleStandardLibrary})
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
			if !tc.want {
				require.Equal(t, originalTarget, edge.To)
				return
			}
			resolved := basetypes.ToNodeFromID(edge.To)
			require.Equal(t, []string{tc.pkg, tc.symbol, tc.receiver}, []string{resolved.PkgName, resolved.Name, resolved.TypeName})
			require.Equal(t, basetypes.ResolutionExternal, edge.ResolutionState)
			require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
			require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			require.Equal(t, basetypes.DeclarationSynthetic, ctx.nodeByID[edge.To].DeclarationOrigin)
		})
	}
}

// TestImportedJavaConstructorCatalog normalizes a named type import before exact method lookup.
func TestImportedJavaConstructorCatalog(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.java", basetypes.LanguageJava, basetypes.KindMethod)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	arity := basetypes.ExactArity(0)
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "OkHttpClient", TypeName: "OkHttpClient", Language: basetypes.LanguageJava, ArgCount: &arity}
	edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, ArgCount: &arity, ResolutionEvidence: basetypes.EvidenceExplicitImport, Meta: map[string]any{basetypes.MetaIsConstructor: true}}
	got, err := New(store).resolveCatalogImportedCallable(ctx, edge, target, importedSymbol{importPath: "okhttp3/OkHttpClient", name: "OkHttpClient", moduleClass: basetypes.ModuleDependency})
	require.NoError(t, err)
	require.True(t, got)
	resolved := basetypes.ToNodeFromID(edge.To)
	require.Equal(t, "okhttp3", resolved.PkgName)
	require.Equal(t, basetypes.ModuleDependency, edge.TargetModuleClass)
	require.Equal(t, true, ctx.nodeByID[edge.To].Meta[basetypes.MetaIsConstructor])
}

// TestPublicPassNilContexts checks that invalid requests preserve the graph and return explicit errors.
func TestPublicPassNilContexts(t *testing.T) {
	resolver := New(newTestStore())
	for _, run := range []func(context.Context) (int, error){resolver.InferImplements, resolver.ResolveDynamicDispatch, resolver.NormalizeExternalCallProvenance, resolver.BindBareNames, resolver.RebindReceivers} {
		count, err := run(nil)
		require.Zero(t, count)
		require.ErrorIs(t, err, graph_store.ErrNilContext)
	}
	resolver.SetLSPHelper(nil)
	var absent *Resolver
	absent.SetStdlibCallableFallbackEnabled(true)
}

// TestCatalogCallableFallbackEvidence keeps uncatalogued package functions explicitly heuristic.
func TestCatalogCallableFallbackEvidence(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "NotCatalogued", Language: basetypes.LanguageGo}
	edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls}
	resolver := New(store)
	resolver.SetStdlibCallableFallbackEnabled(true)
	imported := importedSymbol{importPath: "net/http", name: "NotCatalogued", moduleClass: basetypes.ModuleDependency}
	got, err := resolver.resolveCatalogImportedCallable(ctx, edge, target, imported)
	require.NoError(t, err)
	require.False(t, got)
	imported.moduleClass = basetypes.ModuleStandardLibrary
	got, err = resolver.resolveCatalogImportedCallable(ctx, edge, target, imported)
	require.NoError(t, err)
	require.True(t, got)
	require.Equal(t, basetypes.OriginASTInferred, edge.Origin)
	require.Equal(t, true, edge.Meta[basetypes.MetaCallableFallback])
	require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
	require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceHeuristic)
}

// TestCatalogFieldImportInference requires an imported package exposing the exact receiver field.
func TestCatalogFieldImportInference(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "URL", Language: basetypes.LanguageGo}).ToNodeID(), Kind: basetypes.EdgeReads, SourceFile: caller.FilePath, Meta: map[string]any{basetypes.MetaReceiverType: "Request"}}
	key := ctx.importBindingFileKeyForEdge(edge)
	ctx.bindingsByFile[key] = []graph_store.ImportBinding{{ImportPath: "fmt"}, {ImportPath: "net/http"}, {ImportPath: "net/http"}}
	require.Equal(t, "net/http", inferCatalogFieldImportPath(ctx, edge, "Request", "URL"))
	require.Empty(t, inferCatalogFieldImportPath(ctx, edge, "Request", "Missing"))
	got, err := New(store).resolveCatalogField(ctx, edge, "URL")
	require.NoError(t, err)
	require.True(t, got)
	require.Equal(t, "net/http", basetypes.ToNodeFromID(edge.To).PkgName)
	require.Equal(t, "*net/url.URL", ctx.nodeByID[edge.To].Meta[basetypes.MetaFieldType])

	qualified := &basetypes.Edge{
		From: caller.ID,
		To:   (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Filename", Language: basetypes.LanguageGo}).ToNodeID(),
		Kind: basetypes.EdgeReads, SourceFile: caller.FilePath,
		Meta: map[string]any{basetypes.MetaReceiverType: "mime/multipart.FileHeader"},
	}
	got, err = New(store).resolveCatalogField(ctx, qualified, "Filename")
	require.NoError(t, err)
	require.True(t, got)
	require.Equal(t, "mime/multipart", basetypes.ToNodeFromID(qualified.To).PkgName)
	require.Equal(t, "FileHeader", basetypes.ToNodeFromID(qualified.To).TypeName)
	require.Equal(t, "string", ctx.nodeByID[qualified.To].Meta[basetypes.MetaFieldType])
}
