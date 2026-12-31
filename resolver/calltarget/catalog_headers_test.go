package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestIncludedCatalogSymbol rejects header, namespace, scope, and source homonym mismatches.
func TestIncludedCatalogSymbol(t *testing.T) {
	for _, name := range []string{"valid", "missing header", "local header", "other header", "later header", "ambiguous header", "other namespace", "source declaration", "local qualifier", "unknown lexical facts", "wrong arity", "bare name"} {
		t.Run(name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller}, nil))
			var facts []basetypes.LexicalBindingFact
			if name == "local qualifier" {
				at := basetypes.LexicalPosition{Line: 2, Column: 1}
				facts = append(facts, basetypes.LexicalBindingFact{Name: "cpr", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at})
			}
			if name != "unknown lexical facts" {
				addLexicalFile(t, store, caller, facts)
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1,
				To:       basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Get", Language: basetypes.LanguageCpp}.InitToNodeID(),
				ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)), Meta: map[string]any{basetypes.MetaLookupQualifiedName: "cpr::Get"}}
			binding := graph_store.ImportBinding{ImportPath: "cpr/cpr.h", BindingKind: basetypes.ImportBindingKindInclude, ModuleClass: basetypes.ModuleDependency, StartLine: 1}
			switch name {
			case "local header":
				binding.ModuleClass = basetypes.ModuleLocalProject
			case "other header":
				binding.ImportPath = "local/cpr.h"
			case "later header":
				binding.StartLine = 5
			case "ambiguous header":
				binding.CandidateUnitIDs = []string{"first", "second"}
			case "other namespace":
				edge.Meta[basetypes.MetaLookupQualifiedName] = "local::Get"
			case "wrong arity":
				edge.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(2))
			case "bare name":
				delete(edge.Meta, basetypes.MetaLookupQualifiedName)
			case "source declaration":
				ctx.nodesByName["Get"] = []*basetypes.Node{{FilePath: "source.cpp", QualName: "cpr::Get", Kind: basetypes.KindFunction}}
			}
			if name != "missing header" {
				ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] = []graph_store.ImportBinding{binding}
			}
			got, found := includedCatalogSymbol(ctx, edge)
			require.Equal(t, name == "valid", found)
			if found {
				require.Equal(t, "cpr", got.importPath)
				require.Equal(t, "Get", got.name)
			}
		})
	}
}

// TestIncludedCatalogMethod requires a selected receiver and an exact visible public header.
func TestIncludedCatalogMethod(t *testing.T) {
	for _, name := range []string{"valid", "initialized", "unknown state", "missing header", "local header", "late header", "ambiguous header", "wrong namespace", "wrong type", "wrong arity", "source class", "source method", "local namespace", "unknown receiver", "unknown lexical facts"} {
		t.Run(name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			later := basetypes.LexicalPosition{Line: 90, Column: 1}
			fact := basetypes.LexicalBindingFact{Name: "session", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &later}
			if name == "initialized" {
				fact.InitializedAt = &at
			}
			if name == "unknown state" {
				fact.InitializedAt = nil
			}
			facts := []basetypes.LexicalBindingFact{fact}
			if name == "unknown receiver" {
				facts = nil
			}
			if name == "local namespace" {
				facts = append(facts, basetypes.LexicalBindingFact{Name: "cpr", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at})
			}
			if name != "unknown lexical facts" {
				addLexicalFile(t, store, caller, facts)
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			arity := basetypes.ExactArity(0)
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", TypeName: "*", Language: basetypes.LanguageCpp, ArgCount: &arity}
			edge := &basetypes.Edge{From: caller.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, ArgCount: &arity,
				Meta: map[string]any{basetypes.MetaLexicalName: "session", basetypes.MetaReceiverPath: "session", basetypes.MetaReceiverType: "cpr::Session"}}
			binding := graph_store.ImportBinding{ImportPath: "cpr/cpr.h", BindingKind: basetypes.ImportBindingKindInclude, ModuleClass: basetypes.ModuleDependency, StartLine: 1}
			switch name {
			case "local header":
				binding.ModuleClass = basetypes.ModuleLocalProject
			case "late header":
				binding.StartLine = 5
			case "ambiguous header":
				binding.CandidateUnitIDs = []string{"first", "second"}
			case "wrong namespace":
				edge.Meta[basetypes.MetaReceiverType] = "other::Session"
			case "wrong type":
				edge.Meta[basetypes.MetaReceiverType] = "cpr::Other"
			case "wrong arity":
				edge.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
			case "source class":
				ctx.nodesByName["Session"] = []*basetypes.Node{{FilePath: "source.cpp", QualName: "cpr::Session", Kind: basetypes.KindType}}
			case "source method":
				ctx.nodesByName["Get"] = []*basetypes.Node{{FilePath: "source.cpp", QualName: "cpr::Session::Get", Kind: basetypes.KindMethod}}
			}
			if name != "missing header" {
				ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] = []graph_store.ImportBinding{binding}
			}
			got, err := New(store).resolveIncludedCatalogMethod(ctx, edge, target, "Get")
			require.NoError(t, err)
			require.Equal(t, name == "valid" || name == "initialized", got)
			if got {
				resolved := ctx.targetIdentity(edge)
				require.Equal(t, []string{"cpr", "Session", "Get"}, []string{resolved.PkgName, resolved.TypeName, resolved.Name})
			}
		})
	}
}
