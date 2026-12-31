package calltarget

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// pendingJavaParentOrderGraph controls only the order of persisted direct-parent edges.
type pendingJavaParentOrderGraph struct {
	graph_store.ContextGraphWriter
	childID     string
	parentOrder []string
}

func (g pendingJavaParentOrderGraph) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	edges, err := g.ContextGraphWriter.AllEdgesContext(ctx)
	if err != nil {
		return nil, err
	}
	parentByID := make(map[string]*basetypes.Edge, len(g.parentOrder))
	positions := make([]int, 0, len(g.parentOrder))
	for _, edge := range edges {
		if edge != nil && edge.From == g.childID && edge.Kind == basetypes.EdgeExtends {
			parentByID[edge.To] = edge
		}
	}
	for i, edge := range edges {
		if edge != nil && edge.From == g.childID && edge.Kind == basetypes.EdgeExtends {
			positions = append(positions, i)
		}
	}
	if len(positions) != len(g.parentOrder) {
		return nil, errors.New("fixture did not find every direct parent edge")
	}
	for i, parentID := range g.parentOrder {
		edge := parentByID[parentID]
		if edge == nil {
			return nil, errors.New("fixture parent order references a missing edge")
		}
		edges[positions[i]] = edge
	}
	return edges, nil
}

// TestPendingJavaInheritedFieldResolutionIgnoresSameNameParentOrder checks exact parent identity through both readers.
func TestPendingJavaInheritedFieldResolutionIgnoresSameNameParentOrder(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, reverse := range []bool{false, true} {
			direction := "forward"
			if reverse {
				direction = "reverse"
			}
			t.Run(backend+"/"+direction, func(t *testing.T) {
				var store graph_store.ContextGraphWriter
				switch backend {
				case "memory":
					store = graph_memory.New()
				case "sqlite":
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "parent-order.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}

				child := builtinBoundaryNode(t, "Child", "Child.java", basetypes.LanguageJava, basetypes.KindType)
				owner := builtinBoundaryNode(t, "run", "Child.java", basetypes.LanguageJava, basetypes.KindMethod)
				owner.TypeName = child.Name
				owner.QualName = "app.Child.run"
				owner.InitNodeID()
				parentP := builtinBoundaryNode(t, "Parent", "p/Parent.java", basetypes.LanguageJava, basetypes.KindType)
				parentP.PkgName = "p"
				parentP.QualName = "p.Parent"
				parentP.InitNodeID()
				parentQ := builtinBoundaryNode(t, "Parent", "q/Parent.java", basetypes.LanguageJava, basetypes.KindType)
				parentQ.PkgName = "q"
				parentQ.QualName = "q.Parent"
				parentQ.InitNodeID()
				parentPedge := &basetypes.Edge{From: child.ID, To: parentP.ID, Kind: basetypes.EdgeExtends}
				parentQedge := &basetypes.Edge{From: child.ID, To: parentQ.ID, Kind: basetypes.EdgeExtends}
				canonicalParentEdges := []*basetypes.Edge{parentPedge, parentQedge}
				sortResolverEdges(canonicalParentEdges)
				sortedParentIDs := []string{canonicalParentEdges[0].To, canonicalParentEdges[1].To}
				parentByID := map[string]*basetypes.Node{parentP.ID: parentP, parentQ.ID: parentQ}
				fieldParent := parentByID[sortedParentIDs[0]]
				field := builtinBoundaryNode(t, "value", "p/Parent.java", basetypes.LanguageJava, basetypes.KindField)
				field.FilePath = fieldParent.PkgName + "/Parent.java"
				field.PkgName = fieldParent.PkgName
				field.TypeName = "Parent"
				field.QualName = fieldParent.PkgName + ".Parent.value"
				field.Meta = map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}
				field.InitNodeID()
				sink := builtinBoundaryNode(t, "consume", "Child.java", basetypes.LanguageJava, basetypes.KindMethod)

				referenceFirst := &basetypes.Edge{From: child.ID, To: sink.ID, Kind: basetypes.EdgeReferences, Line: 20}
				referenceSecond := &basetypes.Edge{From: child.ID, To: sink.ID, Kind: basetypes.EdgeReferences, Line: 2}
				if err := store.AddBatchContext(t.Context(), []*basetypes.Node{child, owner, parentP, parentQ, field, sink}, []*basetypes.Edge{
					{From: owner.ID, To: child.ID, Kind: basetypes.EdgeMemberOf},
					{From: field.ID, To: fieldParent.ID, Kind: basetypes.EdgeMemberOf},
					referenceFirst,
					parentPedge,
					referenceSecond,
					parentQedge,
				}); err != nil {
					t.Fatal(err)
				}

				order := append([]string(nil), sortedParentIDs...)
				if reverse {
					order[0], order[1] = order[1], order[0]
				}
				orderedStore := pendingJavaParentOrderGraph{ContextGraphWriter: store, childID: child.ID, parentOrder: order}
				resolver := New(orderedStore)
				rawEdges, err := orderedStore.AllEdgesContext(t.Context())
				require.NoError(t, err)
				var rawParentOrder []string
				var sortedParentEdges []*basetypes.Edge
				var rawOtherOrder []*basetypes.Edge
				for _, edge := range rawEdges {
					if edge != nil && edge.From == child.ID {
						if edge.Kind == basetypes.EdgeExtends {
							rawParentOrder = append(rawParentOrder, edge.To)
							sortedParentEdges = append(sortedParentEdges, edge)
						} else {
							rawOtherOrder = append(rawOtherOrder, edge)
						}
					}
				}
				require.Equal(t, order, rawParentOrder, "fixture must exercise the requested storage order")
				sortResolverEdges(sortedParentEdges)
				var expectedParentOrder []string
				for _, edge := range sortedParentEdges {
					expectedParentOrder = append(expectedParentOrder, edge.To)
				}
				fact := basetypes.DataflowFact{
					Kind: basetypes.EdgeArgOf, TargetID: sink.ID, CallerCallable: owner.ID,
					SourceFile: owner.FilePath, Line: 10,
					SourceKey: basetypes.ToNode{NodeKind: basetypes.KindField, Name: field.Name, TypeName: fieldParent.PkgName + ".Parent", Language: basetypes.LanguageJava, ScopeID: child.ScopeID, IsResolved: false}.InitToNodeID(),
				}
				pendingCtx, err := resolver.buildPendingResolverContext(t.Context())
				require.NoError(t, err)
				gotParentOrder := make([]string, 0, 2)
				var gotOtherOrder []*basetypes.Edge
				for _, edge := range pendingCtx.outEdgesByNode[child.ID] {
					if edge != nil {
						if edge.Kind == basetypes.EdgeExtends {
							gotParentOrder = append(gotParentOrder, edge.To)
						} else {
							gotOtherOrder = append(gotOtherOrder, edge)
						}
					}
				}
				require.Equal(t, expectedParentOrder, gotParentOrder, "pending must restore the full-context relation order")
				require.Equal(t, rawOtherOrder, gotOtherOrder, "sorting parent edges must preserve every other edge order")

				fullCtx, err := buildResolverContext(t.Context(), orderedStore)
				require.NoError(t, err)
				var fullParentOrder []string
				for _, edge := range fullCtx.outEdgesByNode[child.ID] {
					if edge != nil && edge.Kind == basetypes.EdgeExtends {
						fullParentOrder = append(fullParentOrder, edge.To)
					}
				}
				require.Equal(t, expectedParentOrder, fullParentOrder)
				require.Equal(t, child, methodOwnerTypeNode(fullCtx, owner))
				require.True(t, javaSameGraphScope(child, fieldParent))
				require.True(t, javaParentNameMatches(fullCtx, child, fieldParent.PkgName+".Parent", fieldParent))
				require.True(t, javaDeclaredParent(fullCtx, child, fieldParent))
				require.Equal(t, fieldParent, javaUniqueParentType(fullCtx, child, fieldParent.PkgName+".Parent"))
				require.Equal(t, field, func() *basetypes.Node {
					candidate, declared := javaDeclaredMemberField(fullCtx, fieldParent, field.Name)
					require.True(t, declared)
					return candidate
				}())
				pendingEdge := fact.ToEdge(fact.SourceKey)
				parsedSource := basetypes.ToNodeFromID(pendingEdge.From)
				require.Equal(t, basetypes.KindField, parsedSource.NodeKind)
				require.Equal(t, field.Name, parsedSource.Name)
				require.Equal(t, fieldParent.PkgName+".Parent", parsedSource.TypeName)
				require.Equal(t, owner.ID, pendingEdge.Meta[basetypes.MetaCallerCallable])
				require.Equal(t, field, javaInheritedFieldCandidateFrom(fullCtx, owner.ID, parsedSource.TypeName, parsedSource.Name))
				inheritedField, handled := javaInheritedFieldSourceCandidate(fullCtx, pendingEdge)
				require.True(t, handled)
				require.Equal(t, field, inheritedField)
				fullFrom, err := resolver.resolveUnresolvedFromCandidate(fullCtx, pendingEdge, unresolvedFromName(fact.SourceKey))
				require.NoError(t, err)
				require.Equal(t, field.ID, fullFrom, "full context must select the qualified parent field")

				remaining, resolved, err := resolver.ResolvePendingDataflowFacts(t.Context(), []basetypes.DataflowFact{fact})
				require.NoError(t, err)
				require.Empty(t, remaining)
				require.Equal(t, 1, resolved)
				persisted, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
				require.NoError(t, err)
				var resolvedSource *basetypes.Edge
				for _, edge := range persisted {
					if edge != nil && edge.Kind == basetypes.EdgeArgOf && edge.To == sink.ID && edge.SourceFile == owner.FilePath && edge.Line == 10 {
						resolvedSource = edge
						break
					}
				}
				require.NotNil(t, resolvedSource)
				require.Equal(t, field.ID, resolvedSource.From)
				require.Equal(t, basetypes.OriginASTResolved, resolvedSource.Origin)
			})
		}
	}
}

// TestPendingJavaInterfaceParentOrderMatchesFullContext covers multiple same-name interface parents.
func TestPendingJavaInterfaceParentOrderMatchesFullContext(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, reverse := range []bool{false, true} {
			direction := "forward"
			if reverse {
				direction = "reverse"
			}
			t.Run(backend+"/"+direction, func(t *testing.T) {
				var store graph_store.ContextGraphWriter
				switch backend {
				case "memory":
					store = graph_memory.New()
				case "sqlite":
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "interface-parent-order.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}

				child := builtinBoundaryNode(t, "Child", "Child.java", basetypes.LanguageJava, basetypes.KindInterface)
				parentP := builtinBoundaryNode(t, "Parent", "p/Parent.java", basetypes.LanguageJava, basetypes.KindInterface)
				parentP.PkgName = "p"
				parentP.QualName = "p.Parent"
				parentP.InitNodeID()
				parentQ := builtinBoundaryNode(t, "Parent", "q/Parent.java", basetypes.LanguageJava, basetypes.KindInterface)
				parentQ.PkgName = "q"
				parentQ.QualName = "q.Parent"
				parentQ.InitNodeID()
				parentEdges := []*basetypes.Edge{
					{From: child.ID, To: parentP.ID, Kind: basetypes.EdgeExtends},
					{From: child.ID, To: parentQ.ID, Kind: basetypes.EdgeExtends},
				}
				sortResolverEdges(parentEdges)
				expectedOrder := []string{parentEdges[0].To, parentEdges[1].To}
				if err := store.AddBatchContext(t.Context(), []*basetypes.Node{child, parentP, parentQ}, parentEdges); err != nil {
					t.Fatal(err)
				}
				requestedOrder := append([]string(nil), expectedOrder...)
				if reverse {
					requestedOrder[0], requestedOrder[1] = requestedOrder[1], requestedOrder[0]
				}
				orderedStore := pendingJavaParentOrderGraph{ContextGraphWriter: store, childID: child.ID, parentOrder: requestedOrder}
				resolver := New(orderedStore)
				rawEdges, err := orderedStore.AllEdgesContext(t.Context())
				require.NoError(t, err)
				var rawOrder []string
				for _, edge := range rawEdges {
					if edge != nil && edge.From == child.ID && edge.Kind == basetypes.EdgeExtends {
						rawOrder = append(rawOrder, edge.To)
					}
				}
				require.Equal(t, requestedOrder, rawOrder)
				pendingCtx, err := resolver.buildPendingResolverContext(t.Context())
				require.NoError(t, err)
				fullCtx, err := buildResolverContext(t.Context(), orderedStore)
				require.NoError(t, err)
				parentOrder := func(ctx *ResolverContext) []string {
					var result []string
					for _, edge := range ctx.outEdgesByNode[child.ID] {
						if edge != nil && edge.Kind == basetypes.EdgeExtends {
							result = append(result, edge.To)
						}
					}
					return result
				}
				require.Equal(t, expectedOrder, parentOrder(fullCtx))
				require.Equal(t, expectedOrder, parentOrder(pendingCtx))
				firstParent := pendingCtx.nodeByID[expectedOrder[0]]
				secondParent := pendingCtx.nodeByID[expectedOrder[1]]
				require.True(t, javaDeclaredParent(pendingCtx, child, firstParent))
				require.False(t, javaDeclaredParent(pendingCtx, child, secondParent))
			})
		}
	}
}
