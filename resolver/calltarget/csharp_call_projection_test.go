package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestCSharpCallProjectionUsesExactOwnerAndColumn(t *testing.T) {
	caller := builtinBoundaryNode(t, "Run", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	unknown := (basetypes.ToNode{Name: "Hit", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID()
	call := &basetypes.Edge{From: caller.ID, To: unknown, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 8, SourceCol: 9, Origin: basetypes.OriginASTInferredFallback}
	for _, tc := range []struct {
		name, owner         string
		column              int
		ambiguous, selected bool
	}{
		{"exact", caller.ID, 9, false, true},
		{"other column", caller.ID, 10, false, false},
		{"unknown column", caller.ID, 0, false, false},
		{"other owner", "other", 9, false, false},
		{"missing owner", "", 9, false, false},
		{"ambiguous", caller.ID, 9, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := []*basetypes.Edge{call}
			if tc.ambiguous {
				other := *call
				other.To = caller.ID
				calls = append(calls, &other)
			}
			ctx := &ResolverContext{callsBySite: buildCallsiteIndex(calls), nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
			arg := &basetypes.Edge{From: caller.ID, To: caller.ID, Kind: basetypes.EdgeArgOf, SourceFile: caller.FilePath, Line: 8, SourceCol: tc.column, Meta: map[string]any{basetypes.MetaCallerCallable: tc.owner, basetypes.MetaSynthetic: true}}
			require.Equal(t, tc.selected, lexicalProjectionCall(ctx, arg) != nil)
			require.Equal(t, tc.selected, alignLexicalUnknownArgument(ctx, arg))
			if tc.selected {
				require.Equal(t, unknown, arg.To)
				require.Equal(t, call.Origin, arg.Origin)
				require.NotContains(t, arg.Meta, basetypes.MetaSynthetic)
				require.False(t, alignLexicalUnknownArgument(ctx, arg))
			}
		})
	}
}

func TestCSharpCallResultRetainsUnknownPlaceholder(t *testing.T) {
	caller := builtinBoundaryNode(t, "Run", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	callee := builtinBoundaryNode(t, "Hit", "Other.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	unknown := (basetypes.ToNode{Name: "Hit", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID()
	call := &basetypes.Edge{From: caller.ID, To: unknown, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 8, SourceCol: 9}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{call})}
	result := &basetypes.Edge{From: callee.ID, To: caller.ID, Kind: basetypes.EdgeReturnsTo, SourceFile: caller.FilePath, Line: 8, SourceCol: 9, Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID, basetypes.MetaReturnsToCall: true}}
	require.True(t, alignLexicalCallResult(ctx, result))
	require.Equal(t, caller.ID, result.From)
	require.False(t, alignLexicalCallResult(ctx, result))
	call.To = callee.ID
	require.True(t, alignLexicalCallResult(ctx, result))
	require.Equal(t, callee.ID, result.From)
	delete(result.Meta, basetypes.MetaReturnsToCall)
	require.False(t, alignLexicalCallResult(ctx, result))
}
