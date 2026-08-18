package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// scopeNode is a per-binding payload indexed by owner function.
type scopeNode struct {
	id        string
	name      string
	startLine int
	kind      basetypes.NodeKind
}

// BindBareNameScopeRefs rebinds UNRS::<bareName> edges to matching
// KindLocal/KindParam nodes within the enclosing function scope.
func BindBareNameScopeRefs(ctx context.Context, g graph_store.Store) int {
	owned := map[string][]scopeNode{}
	for n := range graph_store.ReadNodesByKindOrZero(ctx, g, basetypes.KindLocal) {
		owner := enclosingFunction(ctx, n.ID, g)
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindLocal,
		})
	}
	for n := range graph_store.ReadNodesByKindOrZero(ctx, g, basetypes.KindParam) {
		owner := enclosingFunction(ctx, n.ID, g)
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindParam,
		})
	}
	if len(owned) == 0 {
		return 0
	}

	var batch []graph_store.EdgeReindex
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeReads, basetypes.EdgeReferences, basetypes.EdgeArgOf, basetypes.EdgeValueFlow,
	} {
		for e := range graph_store.ReadEdgesByKindOrZero(ctx, g, kind) {
			if oldTo := tryBindBareName(ctx, e, owned, g); oldTo != "" {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			}
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return 0
		}
	}
	return len(batch)
}

func tryBindBareName(ctx context.Context, e *basetypes.Edge, owned map[string][]scopeNode, g graph_store.Store) string {
	if e == nil {
		return ""
	}
	targetNode := basetypes.ParseUnifiedNodeID(e.To)
	if targetNode.IsResolved || targetNode.Name == "" {
		return ""
	}
	if !isScopeReferenceTargetKind(targetNode.NodeKind) {
		return ""
	}
	name := targetNode.Name
	ownerID := enclosingFunction(ctx, e.From, g)
	if ownerID == "" {
		return ""
	}
	candidates := owned[ownerID]
	if len(candidates) == 0 {
		return ""
	}
	chosen := pickInScopeBinding(candidates, name, e.Line)
	if chosen == "" || chosen == e.To {
		return ""
	}
	oldTo := e.To
	e.To = chosen
	return oldTo
}

func isScopeReferenceTargetKind(kind basetypes.NodeKind) bool {
	return kind == "" || kind == basetypes.KindLocal || kind == basetypes.KindParam
}

func pickInScopeBinding(owned []scopeNode, name string, refLine int) string {
	var bestLocal struct {
		id   string
		line int
		dups int
	}
	var paramID string
	for _, c := range owned {
		if c.name != name {
			continue
		}
		if c.kind == basetypes.KindLocal {
			if refLine > 0 && c.startLine > refLine {
				continue
			}
			switch {
			case c.startLine > bestLocal.line:
				bestLocal.id = c.id
				bestLocal.line = c.startLine
				bestLocal.dups = 0
			case c.startLine == bestLocal.line && c.id != bestLocal.id:
				bestLocal.dups++
			}
		} else if c.kind == basetypes.KindParam {
			if paramID != "" && paramID != c.id {
				paramID = ""
			} else {
				paramID = c.id
			}
		}
	}
	if bestLocal.id != "" && bestLocal.dups == 0 {
		return bestLocal.id
	}
	return paramID
}

func enclosingFunction(ctx context.Context, id string, g graph_store.Store) string {
	for _, e := range graph_store.ReadOutEdgesOrZero(ctx, g, id) {
		if e.Kind == basetypes.EdgeMemberOf || e.Kind == basetypes.EdgeParamOf {
			return e.To
		}
	}
	return id
}
