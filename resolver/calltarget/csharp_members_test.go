package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestCSharpNestedPartialAccess requires exact containment and matching partial identities.
func TestCSharpNestedPartialAccess(t *testing.T) {
	for _, mode := range []string{"valid", "other scope", "other namespace", "not partial", "sibling", "cycle"} {
		t.Run(mode, func(t *testing.T) {
			caller := builtinBoundaryNode(t, "Run", "Nested.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
			inner := builtinBoundaryNode(t, "Inner", "Nested.cs", basetypes.LanguageCSharp, basetypes.KindType)
			outer := builtinBoundaryNode(t, "Outer", "Nested.cs", basetypes.LanguageCSharp, basetypes.KindType)
			target := builtinBoundaryNode(t, "Outer", "Outer.cs", basetypes.LanguageCSharp, basetypes.KindType)
			for _, node := range []*basetypes.Node{caller, inner, outer, target} {
				node.Meta = make(map[string]any)
				node.ScopeID = "scope"
				node.UnitID = "namespace"
				node.ProjectID = "project"
				node.PkgName = "Demo"
				node.QualName = "Demo." + node.Name
				node.Meta[basetypes.MetaCSharpPartialType] = true
			}
			edges := []*basetypes.Edge{{From: caller.ID, To: inner.ID, Kind: basetypes.EdgeMemberOf}, {From: outer.ID, To: inner.ID, Kind: basetypes.EdgeDefines}}
			switch mode {
			case "other scope":
				target.ScopeID = "other"
			case "other namespace":
				target.QualName = "Other.Outer"
			case "not partial":
				delete(target.Meta, basetypes.MetaCSharpPartialType)
			case "sibling":
				edges = edges[:1]
			case "cycle":
				edges[1].From = inner.ID
			}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{}, outEdgesByNode: map[string][]*basetypes.Edge{}, inEdgesByNode: map[string][]*basetypes.Edge{}}
			for _, node := range []*basetypes.Node{caller, inner, outer, target} {
				ctx.nodeByID[node.ID] = node
			}
			for _, edge := range edges {
				ctx.outEdgesByNode[edge.From] = append(ctx.outEdgesByNode[edge.From], edge)
				ctx.inEdgesByNode[edge.To] = append(ctx.inEdgesByNode[edge.To], edge)
			}
			require.Equal(t, mode == "valid", csharpEnclosingPrivateOwner(ctx, caller, target))
		})
	}
}

// TestCSharpReducedExtensionArity preserves source counts and rejects incompatible receivers.
func TestCSharpReducedExtensionArity(t *testing.T) {
	node := builtinBoundaryNode(t, "Describe", "Extensions.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	node.TypeName = "Extensions"
	node.Meta = make(map[string]any)
	node.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
	node.Meta[basetypes.MetaCSharpExtensionReceiver] = "string"
	for _, receiver := range []string{"value", "Extensions", "Alias", "*"} {
		t.Run(receiver, func(t *testing.T) {
			edge := &basetypes.Edge{To: (basetypes.ToNode{Name: "Describe", TypeName: receiver, Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), Meta: map[string]any{basetypes.MetaLexicalName: receiver}}
			got, known := csharpCandidateArity(nil, edge, node)
			require.True(t, known)
			want := 1
			if receiver == "value" || receiver == "Alias" {
				want = 0
			}
			require.Equal(t, want, got.Min)
			require.Equal(t, 1, *got.Max, "unknown receiver must retain ordinary static-call arity")
			require.Equal(t, 1, node.ArgCount.Min)
			require.Equal(t, 1, *node.ArgCount.Max)
			if receiver == "value" {
				edge.Meta[basetypes.MetaReceiverType] = "int"
				require.False(t, csharpExtensionReceiverCompatible(nil, edge, node))
			}
		})
	}
}

// TestCSharpExtensionInvocationForms distinguishes selected values, type aliases and unknown slots.
func TestCSharpExtensionInvocationForms(t *testing.T) {
	for _, kind := range []string{basetypes.LexicalParameter, basetypes.LexicalVariable, basetypes.LexicalType, basetypes.LexicalImport, "missing"} {
		t.Run(kind, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Run", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			if kind != "missing" {
				addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "receiver", Kind: kind, TypeName: "string", Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}})
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			node := builtinBoundaryNode(t, "Describe", "Extensions.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
			node.TypeName = "Extensions"
			node.Meta = map[string]any{basetypes.MetaCSharpExtensionReceiver: "string"}
			node.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Describe", TypeName: "receiver", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), SourceFile: caller.FilePath, Line: 8, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "receiver"}}
			got, known := csharpCandidateArity(ctx, edge, node)
			require.True(t, known)
			wantMin, wantMax := 0, 0
			wantTypes := []string{"int"}
			if kind == basetypes.LexicalType || kind == basetypes.LexicalImport {
				wantMin, wantMax = 1, 1
				wantTypes = []string{"string", "int"}
			}
			if kind == "missing" {
				wantMax = 1
				wantTypes = nil
			}
			require.Equal(t, wantMin, got.Min)
			require.Equal(t, wantMax, *got.Max)
			require.Equal(t, wantTypes, csharpCandidateTypes(ctx, edge, node, []string{"string", "int"}))
		})
	}
}
