package resolver

import (
	"iter"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/core"
	"github.com/winezer0/parser/basetypes"
)

// memberMethodNodesByType returns typeID → name → method-node for
// every EdgeMemberOf edge whose source is a KindMethod node. Routed
// through the storage layer's MemberMethodsByType capability when the
// backend implements it (the projection ships only the four columns
// the consumer reads — ID / Name / FilePath / StartLine — packed into
// a synthetic *Node that carries no Meta / QualName / Language); falls
// back to the EdgesByKind + per-edge GetNode loop otherwise. Used by
// InferOverrides which keys methods by name and reads ID/FilePath/
// StartLine off the node when it emits an EdgeOverrides edge.
func memberMethodNodesByType(g graph_store.Store) map[string]map[string]*basetypes.Node {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		raw := cap.MemberMethodsByType()
		if len(raw) == 0 {
			return nil
		}
		out := make(map[string]map[string]*basetypes.Node, len(raw))
		for typeID, methods := range raw {
			set := make(map[string]*basetypes.Node, len(methods))
			for _, m := range methods {
				set[m.Name] = &basetypes.Node{
					ID:         m.MethodID,
					Kind:       basetypes.KindMethod,
					Name:       m.Name,
					FilePath:   m.FilePath,
					StartLine:  m.StartLine,
					RepoPrefix: m.RepoPrefix,
				}
			}
			out[typeID] = set
		}
		return out
	}
	out := map[string]map[string]*basetypes.Node{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		method := g.GetNode(e.From)
		if method == nil || method.Kind != basetypes.KindMethod {
			continue
		}
		set := out[e.To]
		if set == nil {
			set = make(map[string]*basetypes.Node)
			out[e.To] = set
		}
		set[method.Name] = method
	}
	return out
}

// structuralParentEdges returns every EdgeExtends / EdgeImplements /
// EdgeComposes edge whose endpoints are both KindType / KindInterface,
// projected as the (FromID, ToID, Origin) tuples InferOverrides
// consumes. Routed through the storage layer's StructuralParentEdges
// capability when the backend implements it (one query — a join with
// kind filters on both sides — no per-edge GetNode); falls back to
// the AllEdges + per-edge GetNode walk otherwise.
func structuralParentEdges(g graph_store.Store) []graph_store.StructuralParentEdgeRow {
	if cap, ok := g.(graph_store.StructuralParentEdges); ok {
		return cap.StructuralParentEdges()
	}
	parentKinds := map[basetypes.EdgeKind]bool{
		basetypes.EdgeExtends:    true,
		basetypes.EdgeImplements: true,
		basetypes.EdgeComposes:   true,
	}
	var out []graph_store.StructuralParentEdgeRow
	for _, e := range g.AllEdges() {
		if e == nil || !parentKinds[e.Kind] {
			continue
		}
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		if from.Kind != basetypes.KindType && from.Kind != basetypes.KindInterface {
			continue
		}
		if to.Kind != basetypes.KindType && to.Kind != basetypes.KindInterface {
			continue
		}
		out = append(out, graph_store.StructuralParentEdgeRow{
			FromID:   from.ID,
			ToID:     to.ID,
			FromKind: from.Kind,
			ToKind:   to.Kind,
			Origin:   e.Origin,
		})
	}
	return out
}

// edgeReceiverType extracts the receiver_type from Edge.Meta, if present.
func edgeReceiverType(e *basetypes.Edge) string {
	if e.Meta == nil {
		return ""
	}
	if rt, ok := e.Meta["receiver_type"].(string); ok {
		return rt
	}
	return ""
}

// nodeReceiverType extracts the receiver type from a method Node.
// 优先读取 TypeName 字段，其次 Meta[basetypes.MetaReceiver]。
func nodeReceiverType(n *basetypes.Node) string {
	if n.TypeName != "" {
		return n.TypeName
	}
	if n.Meta == nil {
		return ""
	}
	if rt, ok := n.Meta[basetypes.MetaReceiver].(string); ok {
		return rt
	}
	return ""
}

// memberMethodInfosByType returns the storage layer's per-type member
// method projection verbatim. Routed through MemberMethodsByType when
// the backend implements it; falls back to an EdgesByKind +
// per-edge GetNode walk that synthesises matching info rows.
func memberMethodInfosByType(g graph_store.Store) map[string][]graph_store.MemberMethodInfo {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		return cap.MemberMethodsByType()
	}
	out := map[string][]graph_store.MemberMethodInfo{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		method := g.GetNode(e.From)
		if method == nil || method.Kind != basetypes.KindMethod {
			continue
		}
		out[e.To] = append(out[e.To], graph_store.MemberMethodInfo{
			MethodID:   method.ID,
			Name:       method.Name,
			FilePath:   method.FilePath,
			StartLine:  method.StartLine,
			RepoPrefix: method.PkgName,
		})
	}
	return out
}

// edgesByKinds yields every edge whose Kind is in the given set,
// using the EdgesByKindsScanner capability when the backend
// implements it (one query — an IN-list scan) and falling back to a
// chain of per-kind EdgesByKind iterators otherwise.
func edgesByKinds(g graph_store.Store, kinds []basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	if scan, ok := g.(graph_store.EdgesByKindsScanner); ok {
		return scan.EdgesByKinds(kinds)
	}
	return func(yield func(*basetypes.Edge) bool) {
		for _, k := range kinds {
			for e := range g.EdgesByKind(k) {
				if !yield(e) {
					return
				}
			}
		}
	}
}

// nodesByKindsOrAll returns every node whose Kind is in the given
// set, using the NodesByKindsScanner capability when the backend
// implements it (a single kind-IN scan) and falling back to
// AllNodes + Go-side filter otherwise.
func nodesByKindsOrAll(g graph_store.Store, kinds ...basetypes.NodeKind) []*basetypes.Node {
	if scan, ok := g.(graph_store.NodesByKindsScanner); ok {
		return scan.NodesByKinds(kinds)
	}
	set := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		set[k] = struct{}{}
	}
	var out []*basetypes.Node
	for _, n := range g.AllNodes() {
		if n == nil {
			continue
		}
		if _, ok := set[n.Kind]; ok {
			out = append(out, n)
		}
	}
	return out
}

// memberMethodsByType returns typeID → method-name-set for every
// EdgeMemberOf edge whose source is a KindMethod node. Routed through
// the storage layer's MemberMethodsByType capability when the backend
// implements it (one query — a join, server-side), falling back to the
// EdgesByKind + per-edge GetNode loop the resolver used before the
// capability landed. Used by InferImplements (and shaped to match its
// existing map[string]map[string]bool API).
func memberMethodsByType(g graph_store.Store) map[string]map[string]bool {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		raw := cap.MemberMethodsByType()
		if len(raw) == 0 {
			return nil
		}
		out := make(map[string]map[string]bool, len(raw))
		for typeID, methods := range raw {
			set := make(map[string]bool, len(methods))
			for _, m := range methods {
				set[m.Name] = true
			}
			out[typeID] = set
		}
		return out
	}
	out := map[string]map[string]bool{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		methodNode := g.GetNode(e.From)
		if methodNode == nil || methodNode.Kind != basetypes.KindMethod {
			continue
		}
		if out[e.To] == nil {
			out[e.To] = make(map[string]bool)
		}
		out[e.To][methodNode.Name] = true
	}
	return out
}

// dirMatchesImport reports whether the (repo-relative) directory dir
// genuinely corresponds to importPath. Unlike a bare last-path-component
// match, dir must be a real *suffix* of the import path — so
// `tree-sitter-c/bindings/go` matches `github.com/x/tree-sitter-c/bindings/go`
// but `tree-sitter-dockerfile/bindings/go` does not. This is the
// precision gate that stops a loose `*/go` match from resolving every
// tree-sitter binding to whichever repo happens to sort first.
//
// Used only to authorise *cross-repo* candidates: a precise import-path
// match is real evidence the caller depends on that repo. Same-repo
// candidates don't need it — a same-repo match can't be the cross-repo
// false positive this guards against.
func dirMatchesImport(dir, importPath string) bool {
	if dir == "" || importPath == "" {
		return false
	}
	return core.PathMatcher{}.DirMatchesImport(dir, importPath)
}

func lastPathComponent(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}
