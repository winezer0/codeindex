package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// bindGenericParamRefs rewrites `UNRS::<name>` edges where the
// name is a generic type parameter declared by the source's
// enclosing function. The Go extractor already materialises
// KindGenericParam nodes with IDs `<func>#tparam:<name>` and an
// EdgeMemberOf back to the owner — the resolver just hasn't been
// consulting them when an in-body reference (`var x T`, return type
// `T`, etc.) lands as `UNRS::T`.
//
// Side benefit beyond stub reduction: `find_usages` on a generic
// type parameter starts working — *"where in this generic function
// is T used?"* — which is a real refactoring query.
//
// Scope is per-function: a function's tparams are visible only
// inside its body. The owner-keyed index built here lets each edge
// resolve in O(1) without re-walking the graph.
func (r *Resolver) bindGenericParamRefs() {
	// owner-function ID → set of tparam-name → tparam-node-id.
	owned := map[string]map[string]string{}
	for n := range r.graph.NodesByKind(basetypes.KindGenericParam) {
		if n.Language != "go" || n.Name == "" {
			continue
		}
		owner := enclosingFunctionForBinding(n.ID, r.graph)
		if owner == "" || owner == n.ID {
			continue
		}
		set, ok := owned[owner]
		if !ok {
			set = map[string]string{}
			owned[owner] = set
		}
		// Don't overwrite — two tparams with the same name in the
		// same function shouldn't happen in valid Go, but be defensive.
		if _, dup := set[n.Name]; dup {
			set[n.Name] = ""
			continue
		}
		set[n.Name] = n.ID
	}
	if len(owned) == 0 {
		return
	}

	var batch []graph_store.EdgeReindex
	// We don't know up front which edge kinds carry type-param refs:
	// EdgeReferences for `var x T`, EdgeTypedAs for parameters typed
	// as T, EdgeReturns for return signature, EdgeInstantiates for
	// generic instantiation expressions. Walk the union.
	for _, k := range []basetypes.EdgeKind{
		basetypes.EdgeReferences,
		basetypes.EdgeTypedAs,
		basetypes.EdgeReturns,
		basetypes.EdgeInstantiates,
	} {
		for e := range r.graph.EdgesByKind(k) {
			if old := r.tryBindGenericParam(e, owned); old != "" {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: old})
			}
		}
	}
	if len(batch) > 0 {
		r.graph.ReindexEdges(batch)
	}
}

// tryBindGenericParam returns the old To value (for batched reindex)
// when the edge was rewritten, or "" when left alone.
func (r *Resolver) tryBindGenericParam(e *basetypes.Edge, owned map[string]map[string]string) string {
	if e == nil {
		return ""
	}
	name := basetypes.ParseUnifiedNodeID(e.To).Name
	if name == "" {
		// Fallback: try bare UNRS::<name> format
		if !strings.HasPrefix(e.To, "UNRS::") {
			return ""
		}
		name = strings.TrimPrefix(e.To, "UNRS::")
	}
	if name == "" || strings.ContainsAny(name, ".*:") {
		return ""
	}
	ownerID := enclosingFunctionForBinding(e.From, r.graph)
	if ownerID == "" {
		return ""
	}
	set := owned[ownerID]
	if len(set) == 0 {
		return ""
	}
	target, ok := set[name]
	if !ok || target == "" || target == e.To {
		return ""
	}
	oldTo := e.To
	e.To = target
	return oldTo
}
