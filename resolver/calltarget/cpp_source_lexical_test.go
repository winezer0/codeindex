package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestCppSourceRequiresExactVisibleDeclaration refuses header guesses, partial facts and wrong kinds.
func TestCppSourceRequiresExactVisibleDeclaration(t *testing.T) {
	for _, mode := range []string{"header", "local", "type", "interface", "field", "later include", "unknown include", "other scope", "unresolved unit", "other unit", "missing index", "incomplete", "dynamic", "unknown", "variable", "other token", "other kind"} {
		t.Run(mode, func(t *testing.T) {
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "choose", "api.hpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee.StartLine, callee.StartCol, callee.EndLine, callee.EndCol = 2, 5, 2, 20
			callee.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			fact := basetypes.LexicalBindingFact{Name: "choose", ScopeID: 1, Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			switch mode {
			case "local":
				callee.FilePath = caller.FilePath
			case "type":
				callee.Kind, fact.Kind = basetypes.KindType, basetypes.LexicalType
			case "interface":
				callee.Kind, fact.Kind = basetypes.KindInterface, basetypes.LexicalType
			case "field":
				callee.Kind, fact.Kind = basetypes.KindField, basetypes.LexicalField
			case "other scope":
				callee.ScopeID = "other"
			case "unknown":
				fact.Kind = basetypes.LexicalUnknown
			case "variable":
				fact.Kind = basetypes.LexicalVariable
			case "other token":
				fact.Declaration.Column++
			case "other kind":
				callee.Kind = basetypes.KindVariable
			}
			snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: mode != "incomplete", Scopes: []basetypes.LexicalScopeFact{{ID: 1, Kind: basetypes.LexicalFile, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 100, Column: 1}, Dynamic: mode == "dynamic"}}, Bindings: []basetypes.LexicalBindingFact{fact}}
			index, err := lexical.New(snapshot)
			require.NoError(t, err)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageCpp, TargetUnitID: callee.UnitID, ResolutionState: basetypes.ResolutionResolved, StartLine: 1}
			if mode == "later include" {
				binding.StartLine = 10
			}
			if mode == "unknown include" {
				binding.StartLine = 0
			}
			if mode == "other unit" {
				binding.TargetUnitID = "other"
			}
			if mode == "unresolved unit" {
				binding.ResolutionState = basetypes.ResolutionUnresolved
			}
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, bindingsByFile: map[importBindingFileKey][]graph_store.ImportBinding{key: {binding}}, lexical: &lexicalContext{files: map[importBindingFileKey]*lexical.Index{{scopeID: callee.ScopeID, filePath: callee.FilePath}: index}}}
			if mode == "missing index" {
				ctx.lexical.files = nil
			}
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1}
			want := mode == "header" || mode == "local" || mode == "type" || mode == "interface" || mode == "field"
			require.Equal(t, want, cppSourceDeclarationProven(ctx, edge, callee))
			require.Equal(t, want, cppQualifiedDeclarationProven(ctx, edge, callee, "choose"))
		})
	}
	require.False(t, cppSourceDeclarationProven(&ResolverContext{lexical: &lexicalContext{}}, &basetypes.Edge{}, &basetypes.Node{Language: basetypes.LanguageCpp}))
}
