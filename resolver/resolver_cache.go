package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// warmLookupCache batches the per-edge GetNode / FindNodesByName
// queries the worker loop would otherwise fire serially. We collect
// every From/To node ID across the pending slice and the bare
// identifier name embedded in each `unresolved::*` target, then issue
// the two batched queries the Store exposes. Workers consult the
// resulting maps via cachedGetNode / cachedFindNodesByName; misses
// fall through to the underlying store.
func (r *Resolver) warmLookupCache(pending []*basetypes.Edge) {
	if len(pending) == 0 {
		return
	}
	idSet := make(map[string]struct{}, len(pending)*2)
	nameSet := make(map[string]struct{}, len(pending))
	qualNameSet := make(map[string]struct{})
	for _, e := range pending {
		if e == nil {
			continue
		}
		if e.From != "" {
			idSet[e.From] = struct{}{}
		}
		// e.To still carries the "unresolved::" (or multi-repo
		// "<repoPrefix>::unresolved::") prefix. Strip it with
		// UnresolvedName, then reduce to the bare identifier the cascade
		// resolvers actually look up ("*.m" -> "m", "extern::p::S" ->
		// "S"). Seeding the embedded identifier — NOT the raw stub id,
		// which matches no node — is what lets the worker's
		// cachedFindNodesByName(InRepo) HIT instead of firing one
		// FindNodesByName(InRepo) query per edge (the warmup storm).
		if name := identifierFromTarget(repoutils.UnresolvedName(e.To)); name != "" {
			nameSet[name] = struct{}{}
		}
		// Receiver types drive the method/field disambiguation passes
		// (receiverIsInterface, same-receiver field/method preference);
		// seed them too so those lookups hit the cache (or its
		// authoritative negative) instead of falling through to a
		// per-edge FindNodesByName.
		if rt := edgeReceiverType(e); rt != "" {
			nameSet[rt] = struct{}{}
		}
		// Import targets resolve by qualified name: resolveImport's first
		// lookup is GetNodeByQualName(importPath), an unindexed scan per
		// import edge on a disk backend. Seed the import path so it hits the
		// qual-name cache (or its authoritative negative) instead.
		if t := repoutils.UnresolvedName(e.To); strings.HasPrefix(t, "import::") {
			if qn := strings.TrimPrefix(t, "import::"); qn != "" {
				qualNameSet[qn] = struct{}{}
			}
		}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	names := make([]string, 0, len(nameSet))
	for n := range nameSet {
		names = append(names, n)
	}
	r.nodeByID = r.graph.GetNodesByIDs(ids)
	r.nodesByName = r.graph.FindNodesByNames(names)
	// Authoritative negatives: a name we queried that has NO node in the
	// graph (stdlib / external method calls — *.QueryRow, *.Errorf,
	// *.Fatalf, *.StringVar, … — dominate the pending set) must be
	// recorded as an empty result, not left absent. Absence means "not
	// pre-warmed" so the cached lookup falls through to a per-edge
	// FindNodesByName scan of the unindexed name column; across 200k+
	// external-method stubs that fall-through IS the warmup hang.
	// Backfilling the negative makes the pre-warmed name set
	// authoritative — the lookup returns empty without touching the store.
	if r.nodesByName == nil {
		r.nodesByName = make(map[string][]*basetypes.Node, len(nameSet))
	}
	for n := range nameSet {
		if _, ok := r.nodesByName[n]; !ok {
			r.nodesByName[n] = nil
		}
	}
	// Fold every candidate node returned by the name lookup into the
	// id cache too: when a worker picks a candidate and the
	// downstream guard (cross_pkg / cross_repo) calls GetNode on the
	// chosen target, the cache should hit instead of falling through
	// to a per-id store call.
	if r.nodeByID == nil && len(r.nodesByName) > 0 {
		r.nodeByID = make(map[string]*basetypes.Node, len(r.nodesByName))
	}
	for _, hits := range r.nodesByName {
		for _, n := range hits {
			if n == nil || n.ID == "" {
				continue
			}
			if _, ok := r.nodeByID[n.ID]; !ok {
				r.nodeByID[n.ID] = n
			}
		}
	}
	// Pre-warm the import qual-name cache + record authoritative negatives,
	// so resolveImport's GetNodeByQualName hits the cache instead of
	// scanning the unindexed qual_name column once per import edge.
	if len(qualNameSet) > 0 {
		qns := make([]string, 0, len(qualNameSet))
		for q := range qualNameSet {
			qns = append(qns, q)
		}
		r.nodesByQualName = r.graph.GetNodesByQualNames(qns)
		if r.nodesByQualName == nil {
			r.nodesByQualName = make(map[string]*basetypes.Node, len(qualNameSet))
		}
		for q := range qualNameSet {
			if _, ok := r.nodesByQualName[q]; !ok {
				r.nodesByQualName[q] = nil
			}
		}
	}
}

// cachedGetNode returns the node for id, consulting the per-pass
// lookup cache first and falling through to the underlying store on
// miss. The cache is a positive-only fast path — absence means "not
// pre-warmed", not "doesn't exist", so a miss still asks the store.
// Outside a ResolveAll pass the cache is nil and every call goes
// straight to the store.
func (r *Resolver) cachedGetNode(id string) *basetypes.Node {
	if id == "" {
		return nil
	}
	if r.nodeByID != nil {
		if n, ok := r.nodeByID[id]; ok {
			return n
		}
	}
	return r.graph.GetNode(id)
}

// cachedFindNodesByName returns the candidates for name, consulting
// the per-pass cache first and falling through to the store on miss.
// Returns the in-cache slice directly when hit — callers MUST treat
// the result as read-only.
func (r *Resolver) cachedFindNodesByName(name string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if r.nodesByName != nil {
		if hits, ok := r.nodesByName[name]; ok {
			return hits
		}
	}
	return r.graph.FindNodesByName(name)
}

// cachedGetNodeByQualName serves resolveImport's qual-name lookup from the
// per-pass cache. A pre-warmed qual_name with no node returns nil
// (authoritative negative — most import paths have no matching package
// node, and the unindexed per-edge GetNodeByQualName scan for them was a
// cold-warmup compute storm); a qual_name absent from the cache falls
// through to the store.
func (r *Resolver) cachedGetNodeByQualName(qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	if r.nodesByQualName != nil {
		if n, ok := r.nodesByQualName[qualName]; ok {
			return n
		}
	}
	return r.graph.GetNodeByQualName(qualName)
}

// cachedFindNodesByNameInRepo is the repo-scoped twin of
// cachedFindNodesByName: name-matched candidates whose RepoPrefix == repo,
// served from the per-pass name cache (filtered in Go) so the
// method/function/type/field cascade doesn't fire one
// FindNodesByNameInRepo query per pending edge — the warmup storm that
// the multi-repo prefixed-stub population (100k+ edges) turned into a
// hang. Falls through to the store on a cache miss, preserving
// correctness; the cache is positive-only (absence means "not
// pre-warmed", not "doesn't exist").
func (r *Resolver) cachedFindNodesByNameInRepo(name, repo string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if r.nodesByName != nil {
		if hits, ok := r.nodesByName[name]; ok {
			var out []*basetypes.Node
			for _, n := range hits {
				if n != nil && n.RepoPrefix == repo {
					out = append(out, n)
				}
			}
			return out
		}
	}
	return r.graph.FindNodesByNameInRepo(name, repo)
}
