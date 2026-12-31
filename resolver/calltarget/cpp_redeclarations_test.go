package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestCppRedeclarations requires exact signatures, visible defaults and a unique included definition.
func TestCppRedeclarations(t *testing.T) {
	for _, mode := range []string{"valid", "other scope", "other class", "other namespace", "other project", "overload", "missing shape", "multiple definitions", "multiple declarations", "late include", "missing include", "definition missing include", "incomplete", "later declaration", "nominal proven", "nominal unproven", "nominal definition only"} {
		t.Run(mode, func(t *testing.T) {
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			decl := builtinBoundaryNode(t, "f", "api.hpp", basetypes.LanguageCpp, basetypes.KindMethod)
			def := builtinBoundaryNode(t, "f", "api.cpp", basetypes.LanguageCpp, basetypes.KindMethod)
			for _, node := range []*basetypes.Node{decl, def} {
				node.TypeName, node.QualName = "A", "A::f"
				node.StartLine, node.StartCol, node.EndLine, node.EndCol = 2, 5, 2, 20
				node.Meta = map[string]any{basetypes.MetaCPPCallableIdentity: `["int","int","","void"]`, basetypes.MetaCPPDefinition: node == def, basetypes.MetaLexicalDeclaration: "2:5"}
			}
			def.StartLine, def.EndLine = 3, 3
			decl.ArgCount = basetypes.ArityPtr(basetypes.ArityRange{Min: 1, Max: basetypes.ExactArity(2).Max})
			def.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(2))
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: mode != "incomplete", Scopes: []basetypes.LexicalScopeFact{{ID: 1, Kind: basetypes.LexicalFile, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 100, Column: 1}}}, Bindings: []basetypes.LexicalBindingFact{{Name: "f", ScopeID: 1, Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}}}
			index, err := lexical.New(snapshot)
			require.NoError(t, err)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageCpp, TargetUnitID: decl.UnitID, ResolutionState: basetypes.ResolutionResolved, StartLine: 1}
			callKey := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			defKey := importBindingFileKey{scopeID: def.ScopeID, filePath: def.FilePath}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: map[string][]*basetypes.Node{"f": {decl, def}}, bindingsByFile: map[importBindingFileKey][]graph_store.ImportBinding{callKey: {binding}, defKey: {binding}}, lexical: &lexicalContext{files: map[importBindingFileKey]*lexical.Index{{scopeID: decl.ScopeID, filePath: decl.FilePath}: index}}}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "f", Language: basetypes.LanguageCpp, NodeKind: basetypes.KindMethod}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1}
			switch mode {
			case "nominal proven", "nominal unproven", "nominal definition only":
				for _, node := range []*basetypes.Node{decl, def} {
					node.Meta[basetypes.MetaCPPCallableIdentity] = `["n::T *","int","","void"]`
					node.Meta[basetypes.MetaCPPNominalTypes] = []string{"n::T"}
				}
				decl.Meta[basetypes.MetaCPPNominalTypesProven] = mode == "nominal proven"
				def.Meta[basetypes.MetaCPPNominalTypesProven] = mode == "nominal definition only"
			case "other scope":
				def.ScopeID = "other"
			case "other class":
				def.TypeName = "B"
			case "other namespace":
				def.QualName = "other::A::f"
			case "other project":
				def.ProjectID = "other"
			case "overload":
				def.Meta[basetypes.MetaCPPCallableIdentity] = `["double","int","","void"]`
			case "missing shape":
				delete(def.Meta, basetypes.MetaCPPCallableIdentity)
			case "multiple definitions":
				copy := *def
				copy.ID = caller.ID
				ctx.nodesByName["f"] = append(ctx.nodesByName["f"], &copy)
			case "multiple declarations":
				copy := *decl
				copy.ID = caller.ID
				ctx.nodesByName["f"] = append(ctx.nodesByName["f"], &copy)
			case "late include":
				ctx.bindingsByFile[callKey][0].StartLine = 5
			case "missing include":
				delete(ctx.bindingsByFile, callKey)
			case "definition missing include":
				delete(ctx.bindingsByFile, defKey)
			case "later declaration":
				edge.SourceFile = decl.FilePath
				edge.Line = 1
			}
			got := cppCallDeclaration(ctx, edge, def)
			if mode == "valid" || mode == "incomplete" || mode == "nominal proven" {
				require.Same(t, decl, got)
				require.Equal(t, []*basetypes.Node{def}, cppCallableCandidates(ctx, edge, []*basetypes.Node{decl, def}))
				if mode == "incomplete" {
					require.NotEqual(t, callablepolicy.Compatible, callablePolicyDecision(ctx, edge, def, basetypes.LanguageCpp).Compatibility)
				}
			} else {
				require.Nil(t, got)
			}
			arity, known := cppCandidateArity(ctx, edge, def)
			require.True(t, known)
			want := 2
			if mode == "valid" || mode == "incomplete" || mode == "nominal proven" {
				want = 1
			}
			require.Equal(t, want, arity.Min)
			require.Equal(t, 2, def.ArgCount.Min)
		})
	}
}
