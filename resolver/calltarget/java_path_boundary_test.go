package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// javaPathGraph supplies exact ownership and inheritance facts for isolated path decisions.
func javaPathGraph(t *testing.T) (*ResolverContext, map[string]*basetypes.Node) {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	for name, kind := range map[string]basetypes.NodeKind{
		"Child": basetypes.KindType, "Parent": basetypes.KindType, "Leaf": basetypes.KindType,
		"caller": basetypes.KindMethod, "factory": basetypes.KindMethod, "execute": basetypes.KindMethod,
		"child": basetypes.KindField, "value": basetypes.KindField,
	} {
		node := builtinBoundaryNode(t, name, "Source.java", basetypes.LanguageJava, kind)
		node.PkgName = "p"
		node.Meta = map[string]any{}
		node.InitNodeID()
		nodes[name] = node
	}
	nodes["Child"].Meta[basetypes.MetaScopeParent] = "Parent"
	nodes["caller"].TypeName = "Child"
	nodes["caller"].InitNodeID()
	nodes["factory"].Meta[basetypes.MetaReturnType] = "Parent"
	nodes["child"].Meta[basetypes.MetaFieldType] = "Leaf"
	nodes["value"].Meta[basetypes.MetaVisibility] = basetypes.VisibilityPublic
	store := newTestStore()
	var list []*basetypes.Node
	for _, node := range nodes {
		list = append(list, node)
	}
	var edges []*basetypes.Edge
	for member, owner := range map[string]string{"caller": "Child", "factory": "Child", "execute": "Leaf", "child": "Parent", "value": "Leaf"} {
		edges = append(edges, &basetypes.Edge{From: nodes[member].ID, To: nodes[owner].ID, Kind: basetypes.EdgeMemberOf})
	}
	edges = append(edges, &basetypes.Edge{From: nodes["Child"].ID, To: nodes["Parent"].ID, Kind: basetypes.EdgeExtends})
	edges = append(edges, &basetypes.Edge{From: nodes["caller"].ID, To: nodes["factory"].ID, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallSiteID: "prefix\x00source\x001\x002"}})
	require.NoError(t, store.AddBatchContext(t.Context(), list, edges))
	return mustBuildResolverContext(t, t.Context(), store), nodes
}

// TestJavaReturnChainBoundaries requires one supplying call, type and owned member.
func TestJavaReturnChainBoundaries(t *testing.T) {
	ctx, nodes := javaPathGraph(t)
	edge := &basetypes.Edge{From: nodes["caller"].ID, To: (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "value", Language: basetypes.LanguageJava}).InitToNodeID(), Kind: basetypes.EdgeReads, Meta: map[string]any{
		basetypes.MetaReceiverCallSite: "other\x00source\x001\x002", basetypes.MetaReceiverFieldPath: "child",
	}}
	require.Equal(t, nodes["factory"], javaReturnChainCall(ctx, edge))
	require.Equal(t, nodes["Leaf"], javaReturnChainReceiver(ctx, edge))
	require.Equal(t, nodes["value"], javaReturnChainField(ctx, edge, "value"))
	changed, err := New(newTestStore()).resolveJavaReturnChainEdge(ctx, edge)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, nodes["value"].ID, edge.To)
	edge.Kind = basetypes.EdgeCalls
	edge.To = (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "execute", Language: basetypes.LanguageJava}).InitToNodeID()
	changed, err = New(newTestStore()).resolveJavaReturnChainEdge(ctx, edge)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, nodes["execute"].ID, edge.To)
	for _, raw := range []string{"", "List<T>", "Leaf[]", "?Leaf", "other.Leaf"} {
		require.Nil(t, javaReturnChainType(ctx, nodes["factory"], raw), raw)
	}
	require.Equal(t, nodes["Leaf"], javaReturnChainType(ctx, nodes["factory"], "p.Leaf"))
	require.False(t, javaReturnChainMethodMember(ctx, nodes["caller"], nodes["Leaf"]))
	require.False(t, javaReturnChainMarked(nil))
	edge.To = (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "value", Language: basetypes.LanguageJava}).InitToNodeID()
	edge.Kind = basetypes.EdgeArgOf
	edge.Meta[basetypes.MetaCallerCallable] = nodes["caller"].ID
	require.Equal(t, nodes["value"], javaReturnChainField(ctx, edge, "value"))
	edge.Meta[basetypes.MetaReceiverFieldPath] = "missing"
	require.Nil(t, javaReturnChainReceiver(ctx, edge))
	edge.Meta[basetypes.MetaReceiverCallSite] = "invalid"
	require.Nil(t, javaReturnChainCall(ctx, edge))
}

// TestJavaInheritedFieldBoundaries checks declaration hiding, access and exact parent evidence.
func TestJavaInheritedFieldBoundaries(t *testing.T) {
	ctx, nodes := javaPathGraph(t)
	edge := &basetypes.Edge{From: nodes["caller"].ID, To: (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "child", Language: basetypes.LanguageJava}).InitToNodeID(), Kind: basetypes.EdgeReads, Meta: map[string]any{basetypes.MetaScopeParent: "Parent"}}
	require.True(t, javaInheritedFieldEdge(edge))
	require.Equal(t, nodes["child"], javaInheritedFieldCandidate(ctx, edge))
	for _, tc := range []struct {
		visibility string
		same, want bool
	}{
		{basetypes.VisibilityPrivate, true, false}, {basetypes.VisibilityPublic, false, true},
		{basetypes.VisibilityProtected, false, true}, {"", true, true}, {"", false, false},
	} {
		nodes["child"].Meta[basetypes.MetaVisibility] = tc.visibility
		require.Equal(t, tc.want, javaInheritedFieldVisible(nodes["child"], tc.same))
	}
	nodes["child"].Meta[basetypes.MetaVisibility] = basetypes.VisibilityPrivate
	require.Nil(t, javaInheritedFieldCandidate(ctx, edge))
	nodes["child"].Meta[basetypes.MetaVisibility] = basetypes.VisibilityPublic
	edge.Kind = basetypes.EdgeArgOf
	edge.Meta[basetypes.MetaCallerCallable] = nodes["caller"].ID
	edge.From = (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "child", TypeName: "Parent", Language: basetypes.LanguageJava}).InitToNodeID()
	field, handled := javaInheritedFieldSourceCandidate(ctx, edge)
	require.True(t, handled)
	require.Equal(t, nodes["child"], field)
	require.Nil(t, javaInheritedFieldCandidateFrom(ctx, nodes["caller"].ID, "Missing", "child"))
	require.Nil(t, javaInheritedFieldCandidateFrom(nil, "", "", ""))
	require.False(t, javaInheritedFieldEdge(nil))
	require.False(t, javaImportedParentMatches("q.Parent", nodes["Parent"]))
	require.True(t, javaImportedParentMatches("p/Parent", nodes["Parent"]))
	require.False(t, javaSameGraphScope(nil, nodes["Parent"]))
	ctx.nodesByName["child"] = append(ctx.nodesByName["child"], nodes["child"])
	field, declared := javaDeclaredMemberField(ctx, nodes["Parent"], "child")
	require.True(t, declared)
	require.Nil(t, field)
	require.Nil(t, javaInheritedFieldCandidateFrom(ctx, nodes["caller"].ID, "Parent", "child"))
}

// TestJavaParentIdentityBoundaries checks qualified parents and unresolved extends identities.
func TestJavaParentIdentityBoundaries(t *testing.T) {
	ctx, nodes := javaPathGraph(t)
	child, parent := nodes["Child"], nodes["Parent"]
	require.True(t, javaParentNameMatches(ctx, child, "p.Parent", parent))
	require.False(t, javaParentNameMatches(ctx, child, "q.Parent", parent))
	key := importBindingFileKey{scopeID: child.ScopeID, filePath: canonicalGraphPath(child.FilePath)}
	ctx.importAliasesByFile[key] = map[string]importedSymbol{"Alias": {importPath: "p.Parent"}}
	require.True(t, javaParentNameMatches(ctx, child, "Alias", parent))
	for _, pkg := range []string{"", "p.Parent"} {
		ctx.outEdgesByNode[child.ID] = []*basetypes.Edge{{From: child.ID, To: (basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Parent", PkgName: pkg}).InitToNodeID(), Kind: basetypes.EdgeExtends}}
		require.True(t, javaDeclaredParent(ctx, child, parent))
	}
	require.Nil(t, javaInheritedFieldCandidateFrom(ctx, nodes["caller"].ID, "Parent", "missing"))
	ctx.outEdgesByNode[child.ID] = nil
	require.False(t, javaDeclaredParent(ctx, child, parent))
	require.False(t, javaFieldMemberOf(ctx, nodes["caller"], parent))
	require.False(t, javaFieldMemberOf(ctx, nodes["value"], parent))
	require.Nil(t, javaInheritedFieldCandidateFrom(ctx, nodes["caller"].ID, "", "child"))
	require.Nil(t, javaInheritedFieldCandidateFrom(ctx, nodes["value"].ID, "Parent", "child"))
	ctx.nodesByName["Leaf"] = append(ctx.nodesByName["Leaf"], nodes["Leaf"])
	require.Nil(t, javaReturnChainType(ctx, nodes["factory"], "Leaf"))
	require.False(t, javaReturnChainMethodMember(nil, nil, nil))
}
