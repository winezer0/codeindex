package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestCFieldRequiresExactReceiverAndHeaderMember rejects namesakes and missing member facts.
func TestCFieldRequiresExactReceiverAndHeaderMember(t *testing.T) {
	for _, mode := range []string{"header", "local", "write", "other unit", "unresolved unit", "missing receiver", "uninitialized receiver", "other receiver", "missing member", "other token", "incomplete", "dynamic", "wrong owner", "wrong kind", "other scope", "missing index", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			caller := builtinBoundaryNode(t, "invoke", "caller.c", basetypes.LanguageC, basetypes.KindFunction)
			field := builtinBoundaryNode(t, "value", "api.h", basetypes.LanguageC, basetypes.KindField)
			field.StartLine, field.StartCol, field.EndLine, field.EndCol, field.TypeName = 2, 5, 2, 10, "Alpha"
			field.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			if mode == "local" {
				field.FilePath = caller.FilePath
			}
			if mode == "wrong owner" {
				field.TypeName = "Beta"
			}
			if mode == "wrong kind" {
				field.Kind = basetypes.KindVariable
			}
			if mode == "other scope" {
				field.ScopeID = "other"
			}
			field.ID = ""
			field.InitNodeID()
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			visible := basetypes.LexicalPosition{Line: 2, Column: 10}
			member := basetypes.LexicalBindingFact{Name: "value", Namespace: basetypes.LexicalNamespaceMember, ScopeID: 2, Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: visible, InitializedAt: &visible}
			receiver := basetypes.LexicalBindingFact{Name: "p", ScopeID: 1, Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: visible, InitializedAt: &visible, TypeName: "Alpha"}
			switch mode {
			case "uninitialized receiver":
				receiver.InitializedAt = nil
			case "other receiver":
				receiver.TypeName = "Beta"
			case "missing member":
				member.Name = "other"
			case "other token":
				member.Declaration.Column++
			}
			snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: mode != "incomplete", Scopes: []basetypes.LexicalScopeFact{
				{ID: 1, Kind: basetypes.LexicalFile, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 100, Column: 1}},
				{ID: 2, ParentID: 1, Kind: basetypes.LexicalClass, Start: basetypes.LexicalPosition{Line: 2, Column: 1}, End: basetypes.LexicalPosition{Line: 3, Column: 1}, Dynamic: mode == "dynamic"},
			}, Bindings: []basetypes.LexicalBindingFact{receiver, member}}
			index, err := lexical.New(snapshot)
			require.NoError(t, err)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageC, TargetUnitID: field.UnitID, ResolutionState: basetypes.ResolutionResolved}
			if mode == "other unit" {
				binding.TargetUnitID = "other"
			}
			if mode == "unresolved unit" {
				binding.ResolutionState = basetypes.ResolutionUnresolved
			}
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: map[string][]*basetypes.Node{"value": {field}}, bindingsByFile: map[importBindingFileKey][]graph_store.ImportBinding{key: {binding}}, lexical: &lexicalContext{files: map[importBindingFileKey]*lexical.Index{key: index, {scopeID: field.ScopeID, filePath: field.FilePath}: index}}}
			if mode == "missing index" {
				delete(ctx.lexical.files, importBindingFileKey{scopeID: field.ScopeID, filePath: field.FilePath})
			}
			if mode == "ambiguous" {
				second := *field
				second.ID = "another-member"
				ctx.nodesByName["value"] = append(ctx.nodesByName["value"], &second)
			}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "value", TypeName: "Alpha", Language: basetypes.LanguageC, NodeKind: basetypes.KindField}).InitToNodeID(), Kind: basetypes.EdgeReads, SourceFile: caller.FilePath, Line: 10, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "p"}}
			if mode == "write" {
				edge.Kind = basetypes.EdgeWrites
			}
			if mode == "missing receiver" {
				delete(edge.Meta, basetypes.MetaLexicalName)
			}
			if mode == "header" || mode == "local" || mode == "write" {
				require.Equal(t, field, cFieldCandidate(ctx, edge))
			} else {
				require.Nil(t, cFieldCandidate(ctx, edge))
			}
		})
	}
	require.Nil(t, cFieldCandidate(nil, nil))
	require.Nil(t, cFieldCandidate(&ResolverContext{}, &basetypes.Edge{}))
}
