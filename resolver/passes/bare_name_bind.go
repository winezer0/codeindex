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

// BindBareNameScopeRefs rebinds canonical unresolved local/parameter references
// to matching KindLocal/KindParam nodes within the enclosing function scope.
func BindBareNameScopeRefs(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	owned := map[string][]scopeNode{}
	locals, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindLocal)
	if err != nil {
		return 0, err
	}
	for n := range locals {
		owner, err := enclosingFunction(ctx, n.ID, g)
		if err != nil {
			return 0, err
		}
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindLocal,
		})
	}
	params, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindParam)
	if err != nil {
		return 0, err
	}
	for n := range params {
		owner, err := enclosingFunction(ctx, n.ID, g)
		if err != nil {
			return 0, err
		}
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindParam,
		})
	}
	if len(owned) == 0 {
		return 0, nil
	}

	var batch []graph_store.EdgeReindex
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeReads, basetypes.EdgeReferences, basetypes.EdgeArgOf, basetypes.EdgeValueFlow,
	} {
		edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, kind)
		if err != nil {
			return 0, err
		}
		for e := range edges {
			if oldKey, changed, err := tryBindBareName(ctx, e, owned, g); err != nil {
				return 0, err
			} else if changed {
				batch = append(batch, graph_store.NewEdgeReindex(e, oldKey))
			}
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return 0, err
		}
	}
	return len(batch), nil
}

func tryBindBareName(ctx context.Context, e *basetypes.Edge, owned map[string][]scopeNode, g graph_store.ContextGraphWriter) (basetypes.EdgeKey, bool, error) {
	if e == nil {
		return basetypes.EdgeKey{}, false, nil
	}
	targetNode := basetypes.ParseUnifiedNodeID(e.To)
	if targetNode.IsResolved || targetNode.Name == "" {
		return basetypes.EdgeKey{}, false, nil
	}
	if !isScopeReferenceTargetKind(targetNode.NodeKind) {
		return basetypes.EdgeKey{}, false, nil
	}
	name := targetNode.Name
	ownerID, err := enclosingFunction(ctx, e.From, g)
	if err != nil {
		return basetypes.EdgeKey{}, false, err
	}
	if ownerID == "" {
		return basetypes.EdgeKey{}, false, nil
	}
	candidates := owned[ownerID]
	if len(candidates) == 0 {
		return basetypes.EdgeKey{}, false, nil
	}
	chosen := pickInScopeBinding(candidates, name, e.Line)
	if chosen == "" || chosen == e.To {
		return basetypes.EdgeKey{}, false, nil
	}
	oldKey := basetypes.EdgeKeyOf(e)
	if _, changed := graph_store.RetargetEdge(e, chosen); !changed {
		return basetypes.EdgeKey{}, false, nil
	}
	return oldKey, true, nil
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

func enclosingFunction(ctx context.Context, id string, g graph_store.ContextReader) (string, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, g, id)
	if err != nil {
		return "", err
	}
	for _, e := range edges {
		if e.Kind == basetypes.EdgeMemberOf || e.Kind == basetypes.EdgeParamOf {
			return e.To, nil
		}
	}
	return id, nil
}
