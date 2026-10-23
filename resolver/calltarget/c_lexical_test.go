package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestCOrdinaryCallableBoundaries keeps tags and labels separate from callable ordinary names.
func TestCOrdinaryCallableBoundaries(t *testing.T) {
	for _, mode := range []string{"function", "parameter", "variable", "typedef", "tag", "label", "uninitialized", "missing", "other declaration", "other file"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.c", basetypes.LanguageC, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "choose", "caller.c", basetypes.LanguageC, basetypes.KindFunction)
			callee.StartLine, callee.StartCol = 2, 5
			callee.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			callee.ID = ""
			callee.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee}, nil))
			at := basetypes.LexicalPosition{Line: callee.StartLine, Column: callee.StartCol}
			fact := basetypes.LexicalBindingFact{Name: "choose", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			switch mode {
			case "parameter":
				fact.Kind = basetypes.LexicalParameter
			case "variable":
				fact.Kind = basetypes.LexicalVariable
			case "typedef":
				fact.Kind = basetypes.LexicalType
			case "tag":
				fact.Namespace = basetypes.LexicalNamespaceTag
			case "label":
				fact.Namespace = basetypes.LexicalNamespaceLabel
			case "uninitialized":
				fact.InitializedAt = nil
			case "other declaration":
				at.Column++
				fact.Declaration, fact.VisibleFrom = at, at
			}
			if mode != "missing" {
				addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "choose"}}
			blocked := mode == "parameter" || mode == "variable" || mode == "typedef" || mode == "uninitialized" || mode == "missing"
			require.Equal(t, blocked, cLexicalBlocked(ctx, edge, "different target spelling"))
			if mode == "other file" {
				callee.FilePath = "other.c"
			}
			matched, applicable := cLexicalCandidate(ctx, edge, callee)
			require.True(t, applicable)
			require.Equal(t, blocked || mode == "function", matched)
		})
	}
}

// TestCAdapterMissingEvidence rejects incomplete source declarations and irrelevant edges.
func TestCAdapterMissingEvidence(t *testing.T) {
	require.False(t, cFunctionDeclarationProven(nil, nil))
	require.False(t, cFunctionDeclarationProven(&ResolverContext{}, &basetypes.Node{}))
	require.False(t, cFunctionDeclarationProven(&ResolverContext{lexical: &lexicalContext{}}, &basetypes.Node{}))
	require.False(t, cLexicalBlocked(nil, &basetypes.Edge{}, "choose"))
	matched, applicable := cLexicalCandidate(nil, &basetypes.Edge{}, nil)
	require.False(t, matched)
	require.False(t, applicable)
}

// TestCHeaderRequiresResolvedUnitAndCompleteDeclaration rejects name-only include guesses.
func TestCHeaderRequiresResolvedUnitAndCompleteDeclaration(t *testing.T) {
	for _, mode := range []string{"header", "other unit", "unresolved", "incomplete", "unknown declaration", "tag", "other name", "other token", "implicit", "uninitialized", "dynamic"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.c", basetypes.LanguageC, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "choose", "api.h", basetypes.LanguageC, basetypes.KindFunction)
			callee.StartLine, callee.StartCol = 2, 5
			callee.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5", basetypes.MetaPrototype: true}
			callee.ID = ""
			callee.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee}, nil))
			addLexicalFile(t, store, caller, nil)
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			visible := basetypes.LexicalPosition{Line: 2, Column: 20}
			fact := basetypes.LexicalBindingFact{ScopeID: 1, Name: "choose", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: visible, InitializedAt: &visible}
			switch mode {
			case "unknown declaration":
				fact.Kind = basetypes.LexicalUnknown
			case "tag":
				fact.Namespace = basetypes.LexicalNamespaceTag
			case "other name":
				fact.Name = "different"
			case "other token":
				fact.Declaration.Column++
			case "implicit":
				fact.Implicit = true
				fact.Declaration = basetypes.LexicalPosition{}
			case "uninitialized":
				fact.InitializedAt = nil
			}
			snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: mode != "incomplete", Scopes: []basetypes.LexicalScopeFact{{ID: 1, Kind: basetypes.LexicalFile, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 100, Column: 1}, Dynamic: mode == "dynamic"}}, Bindings: []basetypes.LexicalBindingFact{fact}}
			wire, err := lexical.Encode(snapshot)
			require.NoError(t, err)
			file := *callee
			file.ID, file.Kind, file.Name, file.StartLine, file.StartCol = "", basetypes.KindFile, "api.h", 0, 0
			file.Meta = map[string]any{basetypes.MetaLexicalSnapshot: wire}
			file.InitNodeID()
			require.NoError(t, store.AddNodeContext(t.Context(), &file))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageC, TargetUnitID: callee.UnitID, ResolutionState: basetypes.ResolutionResolved}
			if mode == "other unit" {
				binding.TargetUnitID = "other"
			}
			if mode == "unresolved" {
				binding.ResolutionState = basetypes.ResolutionUnresolved
			}
			ctx.bindingsByFile[importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}] = []graph_store.ImportBinding{binding}
			edge := &basetypes.Edge{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1}
			matched, applicable := cLexicalCandidate(ctx, edge, callee)
			require.True(t, applicable)
			require.Equal(t, mode == "header", matched)
		})
	}
}
