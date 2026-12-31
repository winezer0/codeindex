package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
)

// TestImportedExtensionAliasRetention preserves a source alias before replacing the external target name.
func TestImportedExtensionAliasRetention(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "consumeText", Method: "consumeText", Language: basetypes.LanguageKotlin}
	edge := &basetypes.Edge{From: caller.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 9}
	resolver := New(store)
	require.True(t, resolver.resolveUnmatchedImportedSymbol(ctx, edge, target, importedSymbol{importPath: "io.ktor.client.statement", name: "bodyAsText", moduleClass: basetypes.ModuleDependency}))
	require.Equal(t, "consumeText", edge.Meta[basetypes.MetaImportLocalName])
	ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] = []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed, LocalName: "differentAlias", ImportedName: "bodyAsText", ImportPath: "io.ktor.client.statement", StartLine: 1}}
	edge.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(0))
	edge.Meta[basetypes.MetaCallReceiverValues] = []string{"response"}
	resolved, err := resolver.resolveImportedExtension(ctx, edge, "bodyAsText")
	require.NoError(t, err)
	require.False(t, resolved)
}

// TestImportedExtensionReceiverAuthority separates declaration packages from actual receiver ownership.
func TestImportedExtensionReceiverAuthority(t *testing.T) {
	method, ok := externalapi.LookupReceiverMethod(basetypes.LanguageKotlin, "io.ktor.client.request", "HttpClient", "get")
	require.True(t, ok)
	catalog := importedExtensionCatalog{method: method}
	for _, tc := range []struct {
		name, pkg, receiver, method string
		language                    string
		want                        bool
	}{
		{"owning package", "io.ktor.client", "HttpClient", "get", basetypes.LanguageKotlin, true},
		{"declaration package", "io.ktor.client.request", "HttpClient", "get", basetypes.LanguageKotlin, false},
		{"other receiver", "io.ktor.client", "HttpResponse", "get", basetypes.LanguageKotlin, false},
		{"other method", "io.ktor.client", "HttpClient", "post", basetypes.LanguageKotlin, false},
		{"other language", "io.ktor.client", "HttpClient", "get", basetypes.LanguageJava, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actual, found := catalog.LookupMethod(tc.language, tc.pkg, tc.receiver, tc.method)
			require.Equal(t, tc.want, found)
			if found {
				require.Equal(t, method.ArgCount, actual.ArgCount)
			}
		})
	}
}

// TestImportedExtensionRejectsUnprovenCalls preserves unknown and ambiguous actual signatures.
func TestImportedExtensionRejectsUnprovenCalls(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	for _, name := range []string{"nil edge", "unknown arity", "ranged arity", "missing receiver", "multiple receivers", "wrong language", "wrong kind", "missing import"} {
		t.Run(name, func(t *testing.T) {
			arity := basetypes.ExactArity(1)
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Language: basetypes.LanguageKotlin, Name: "get"}
			edge := &basetypes.Edge{From: caller.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, ArgCount: &arity,
				SourceFile: caller.FilePath, Line: 10, Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{"client"}}}
			switch name {
			case "nil edge":
				edge = nil
			case "unknown arity":
				edge.ArgCount = nil
			case "ranged arity":
				maximum := 2
				edge.ArgCount.Max = &maximum
			case "missing receiver":
				delete(edge.Meta, basetypes.MetaCallReceiverValues)
			case "multiple receivers":
				edge.Meta[basetypes.MetaCallReceiverValues] = []string{"client", "other"}
			case "wrong language":
				target.Language = basetypes.LanguageJava
				edge.To = target.InitToNodeID()
			case "wrong kind":
				edge.Kind = basetypes.EdgeReads
			}
			resolved, err := New(store).resolveImportedExtension(ctx, edge, "get")
			require.NoError(t, err)
			require.False(t, resolved)
		})
	}
}
