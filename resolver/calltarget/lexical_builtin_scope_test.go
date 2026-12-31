package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestLexicalBuiltinScope tests language order rules without leaking unrelated bindings.
func TestLexicalBuiltinScope(t *testing.T) {
	for _, tc := range []struct {
		name, language             string
		kind                       basetypes.NodeKind
		line, col                  int
		foreign, sibling, receiver bool
		want                       bool
	}{
		{name: "go prior local", language: basetypes.LanguageGo, kind: basetypes.KindLocal, line: 3, col: 2, want: true},
		{name: "go future local", language: basetypes.LanguageGo, kind: basetypes.KindLocal, line: 5, col: 2},
		{name: "go same line prior", language: basetypes.LanguageGo, kind: basetypes.KindVariable, line: 4, col: 2, want: true},
		{name: "go same line future", language: basetypes.LanguageGo, kind: basetypes.KindVariable, line: 4, col: 12},
		{name: "go unknown line", language: basetypes.LanguageGo, kind: basetypes.KindLocal},
		{name: "python future local", language: basetypes.LanguagePython, kind: basetypes.KindLocal, line: 5, want: true},
		{name: "javascript parameter", language: basetypes.LanguageJavaScript, kind: basetypes.KindParam, want: true},
		{name: "typescript future local", language: basetypes.LanguageTypeScript, kind: basetypes.KindLocal, line: 5, want: true},
		{name: "unsupported language", language: basetypes.LanguageRuby, kind: basetypes.KindParam},
		{name: "foreign file", language: basetypes.LanguageGo, kind: basetypes.KindParam, foreign: true},
		{name: "other function", language: basetypes.LanguageGo, kind: basetypes.KindParam, sibling: true},
		{name: "receiver call", language: basetypes.LanguageGo, kind: basetypes.KindParam, receiver: true},
		{name: "type declaration", language: basetypes.LanguageGo, kind: basetypes.KindType, line: 3, col: 1, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "caller", tc.language, basetypes.KindFunction)
			other := builtinBoundaryNode(t, "Other", "caller", tc.language, basetypes.KindFunction)
			local := builtinBoundaryNode(t, "len", caller.FilePath, tc.language, tc.kind)
			local.StartLine, local.StartCol = tc.line, tc.col
			if tc.foreign {
				local.FilePath = "other"
			}
			local.InitNodeID()
			owner := caller.ID
			if tc.sibling {
				owner = other.ID
			}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, other, local}, []*basetypes.Edge{{From: local.ID, To: owner, Kind: basetypes.EdgeMemberOf}}))
			if supportsLexicalLanguage(tc.language) {
				var bindings []basetypes.LexicalBindingFact
				if !tc.foreign && !tc.sibling && (tc.line > 0 || tc.kind == basetypes.KindParam) {
					at := basetypes.LexicalPosition{Line: tc.line, Column: tc.col}
					if at.Column == 0 {
						at.Column = 1
					}
					if tc.language != basetypes.LanguageGo {
						at = basetypes.LexicalPosition{Line: 1, Column: 1}
					}
					if tc.kind == basetypes.KindParam {
						at = basetypes.LexicalPosition{Line: 1, Column: 1}
					}
					bindings = append(bindings, basetypes.LexicalBindingFact{Name: "len", ScopeID: 1, Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at})
				}
				addLexicalFile(t, store, caller, bindings)
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			call := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: tc.language}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 10}
			if tc.receiver {
				call.Meta = map[string]any{basetypes.MetaReceiver: "item"}
			}
			require.Equal(t, tc.want, lexicalBuiltinShadow(ctx, call, "len"))
			require.False(t, lexicalBuiltinShadow(ctx, call, "other"))
		})
	}
	require.False(t, lexicalBuiltinShadow(nil, nil, "len"))
}
