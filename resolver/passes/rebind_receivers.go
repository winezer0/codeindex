package passes

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveMethodCallRebind fixes Go EdgeMemberOf edges where the target is a
// placeholder <methodfile>::TypeName ID, rebinding them to the canonical type node.
// Returns the number of rebound edges.
func ResolveMethodCallRebind(ctx context.Context, g graph_store.Store) int {
	type pkgKey struct{ pkg, name string }
	typesIdx := make(map[pkgKey]string)
	for _, kind := range []basetypes.NodeKind{basetypes.KindType, basetypes.KindInterface} {
		for n := range graph_store.ReadNodesByKindOrZero(ctx, g, kind) {
			if n.Name == "" || n.FilePath == "" {
				continue
			}
			if n.Language != "go" {
				continue
			}
			k := pkgKey{filepath.Dir(n.FilePath), n.Name}
			if existing, ok := typesIdx[k]; ok && existing != n.ID {
				typesIdx[k] = ""
				continue
			}
			typesIdx[k] = n.ID
		}
	}
	if len(typesIdx) == 0 {
		return 0
	}

	var memberOf []*basetypes.Edge
	ids := make(map[string]struct{})
	for e := range graph_store.ReadEdgesByKindOrZero(ctx, g, basetypes.EdgeMemberOf) {
		memberOf = append(memberOf, e)
		if e.From != "" {
			ids[e.From] = struct{}{}
		}
		if e.To != "" {
			ids[e.To] = struct{}{}
		}
	}
	if len(memberOf) == 0 {
		return 0
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	nodes := graph_store.ReadNodesByIDsOrZero(ctx, g, idList)

	var batch []graph_store.EdgeReindex
	for _, e := range memberOf {
		method := nodes[e.From]
		if method == nil || method.Language != "go" || method.Kind != basetypes.KindMethod {
			continue
		}
		if n := nodes[e.To]; n != nil && (n.Kind == basetypes.KindType || n.Kind == basetypes.KindInterface) {
			continue
		}
		toStr := e.To
		i := strings.LastIndex(toStr, "::")
		if i <= 0 {
			continue
		}
		file := toStr[:i]
		typeName := toStr[i+2:]
		if file == "" || typeName == "" {
			continue
		}
		canonicalID, ok := typesIdx[pkgKey{filepath.Dir(file), typeName}]
		if !ok || canonicalID == "" || canonicalID == toStr {
			continue
		}
		oldTo := toStr
		e.To = canonicalID
		batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return 0
		}
	}
	return len(batch)
}
