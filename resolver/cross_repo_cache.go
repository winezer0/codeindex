package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// warmLookupCache batches the per-edge GetNode / FindNodesByName the
// cross-repo worker loop would otherwise fire serially — the mirror of
// Resolver.warmLookupCache (resolver.go). It includes the authoritative
// negative: a queried name with no node records an empty result, so the
// 200k+ external-call stubs return from the cache instead of each
// scanning the unindexed name column (the warmup hang).
func (cr *CrossRepoResolver) warmLookupCache(pending []*basetypes.Edge) {
	if len(pending) == 0 {
		return
	}
	idSet := make(map[string]struct{}, len(pending))
	nameSet := make(map[string]struct{}, len(pending))
	qualNameSet := make(map[string]struct{})
	for _, e := range pending {
		if e == nil {
			continue
		}
		if e.From != "" {
			idSet[e.From] = struct{}{}
		}
		bare := repoutils.UnresolvedName(e.To)
		if name := identifierFromTarget(bare); name != "" {
			nameSet[name] = struct{}{}
		}
		// Seed the RAW unresolved name too. This is pure scan-avoidance and
		// changes no resolution outcome: the legit cross-repo matches use the
		// bare identifier (seeded above) and resolve fine. The problem is the
		// EXTERNAL / unresolvable residual that dominates this pass (stdlib +
		// out-of-tree "calls" that never match a node): resolveFunctionCall
		// looks them up by their full target (e.g. "extern::pkg::Foo"), which
		// the stripped pre-warm key ("Foo") didn't cover, so they missed the
		// cache and fell through to a per-edge FindNodesByName scan — the
		// parallel cross-repo storm. Seeding the raw form lets them hit the
		// authoritative negative instead of scanning.
		if bare != "" {
			nameSet[bare] = struct{}{}
		}
		// Import targets: mirror resolveEdge's dispatch (TrimPrefix of the
		// bare unresolved:: form) so the seeded qual-name matches what
		// resolveImport looks up via GetNodeByQualName.
		if t := strings.TrimPrefix(e.To, unresolvedPrefix); strings.HasPrefix(t, "import::") {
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
	cr.nodeByID = cr.graph.GetNodesByIDs(ids)
	cr.nodesByName = cr.graph.FindNodesByNames(names)
	// Authoritative negatives: record an empty result for every queried
	// name that has no node, so the cached lookup returns empty instead
	// of falling through to a per-edge FindNodesByName scan.
	if cr.nodesByName == nil {
		cr.nodesByName = make(map[string][]*basetypes.Node, len(nameSet))
	}
	for n := range nameSet {
		if _, ok := cr.nodesByName[n]; !ok {
			cr.nodesByName[n] = nil
		}
	}
	// Fold every candidate node into the id cache too, so a downstream
	// GetNode on a chosen target hits instead of going to the store.
	if cr.nodeByID == nil && len(cr.nodesByName) > 0 {
		cr.nodeByID = make(map[string]*basetypes.Node, len(cr.nodesByName))
	}
	for _, hits := range cr.nodesByName {
		for _, n := range hits {
			if n == nil || n.ID == "" {
				continue
			}
			if _, ok := cr.nodeByID[n.ID]; !ok {
				cr.nodeByID[n.ID] = n
			}
		}
	}
	// Index the name hits by repo so resolveFunctionCall / resolveMethodCall
	// collect ONLY the caller's reachable-repo, same-language candidates
	// instead of fetching every same-named node across all repos + languages
	// and discarding the unreachable majority per edge (the cross-repo
	// candidate-iteration cost). Every pre-warmed name gets an entry (empty
	// for an authoritative negative) so scopedCandidates can distinguish
	// "pre-warmed, no node" (return empty) from "not pre-warmed" (fall
	// through to the flat cache).
	cr.nodesByNameRepo = make(map[string]map[string][]*basetypes.Node, len(cr.nodesByName))
	for name, hits := range cr.nodesByName {
		byRepo := make(map[string][]*basetypes.Node)
		for _, n := range hits {
			if n == nil {
				continue
			}
			byRepo[n.RepoPrefix] = append(byRepo[n.RepoPrefix], n)
		}
		cr.nodesByNameRepo[name] = byRepo
	}
	// Pre-warm the import qual-name cache + authoritative negatives, so
	// resolveImport's GetNodeByQualName hits instead of scanning the
	// unindexed qual_name column per cross-repo import edge.
	if len(qualNameSet) > 0 {
		qns := make([]string, 0, len(qualNameSet))
		for q := range qualNameSet {
			qns = append(qns, q)
		}
		cr.nodesByQualName = cr.graph.GetNodesByQualNames(qns)
		if cr.nodesByQualName == nil {
			cr.nodesByQualName = make(map[string]*basetypes.Node, len(qualNameSet))
		}
		for q := range qualNameSet {
			if _, ok := cr.nodesByQualName[q]; !ok {
				cr.nodesByQualName[q] = nil
			}
		}
	}
}

func (cr *CrossRepoResolver) clearLookupCache() {
	cr.nodeByID = nil
	cr.nodesByName = nil
	cr.nodesByNameRepo = nil
	cr.nodesByQualName = nil
}

// scopedCandidates returns the candidates named `name` the caller of e could
// plausibly resolve to: nodes in the caller's own repo, a repo its file
// imports (reachableReposByFile), or no repo (synthetic) — AND of the
// caller's language (a Go call can't bind a same-named TypeScript symbol).
// This applies the import + language prune at the SOURCE: cachedFindNodesByName
// returns every same-named node across all repos and languages (thousands for
// a common name), which the per-edge loops then iterate and discard; the
// per-pass name→repo index collects only the relevant few. Names absent from
// the index (not pre-warmed) fall through to the flat cache, preserving the
// negative-cache + correctness contract.
func (cr *CrossRepoResolver) scopedCandidates(e *basetypes.Edge, name string) []*basetypes.Node {
	byRepo, ok := cr.nodesByNameRepo[name]
	if !ok {
		return cr.cachedFindNodesByName(name)
	}
	if len(byRepo) == 0 {
		return nil // pre-warmed, no node (authoritative negative)
	}
	caller := cr.cachedGetNode(e.From)
	callerRepo, callerLang, callerFile := "", "", e.SourceFile
	if caller != nil {
		callerRepo = caller.RepoPrefix
		callerLang = caller.Language
		if caller.Kind == basetypes.KindFile {
			callerFile = caller.ID
		} else if caller.FilePath != "" {
			callerFile = caller.FilePath
		}
	}
	reachableRepos := cr.reachableReposByFile[callerFile]
	var out []*basetypes.Node
	keep := func(repo string) {
		for _, n := range byRepo[repo] {
			if callerLang == "" || n.Language == "" || n.Language == callerLang {
				out = append(out, n)
			}
		}
	}
	keep(callerRepo)
	if callerRepo != "" {
		keep("") // synthetic / no-repo nodes are always reachable
	}
	for r := range reachableRepos {
		if r != callerRepo && r != "" {
			keep(r)
		}
	}
	return out
}

// cachedGetNode consults the per-pass id cache first, falling through to
// the store on a miss (positive-only: absence means "not pre-warmed").
func (cr *CrossRepoResolver) cachedGetNode(id string) *basetypes.Node {
	if id == "" {
		return nil
	}
	if cr.nodeByID != nil {
		if n, ok := cr.nodeByID[id]; ok {
			return n
		}
	}
	return cr.graph.GetNode(id)
}

// cachedFindNodesByName consults the per-pass name cache first. A
// pre-warmed name with no node returns empty (authoritative negative);
// a name absent from the cache falls through to the store.
func (cr *CrossRepoResolver) cachedFindNodesByName(name string) []*basetypes.Node {
	if name == "" {
		return nil
	}
	if cr.nodesByName != nil {
		if hits, ok := cr.nodesByName[name]; ok {
			return hits
		}
	}
	return cr.graph.FindNodesByName(name)
}

// cachedGetNodeByQualName serves resolveImport's qual-name lookup from the
// per-pass cache (authoritative negative for queried-but-absent import
// paths), mirroring Resolver.cachedGetNodeByQualName.
func (cr *CrossRepoResolver) cachedGetNodeByQualName(qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	if cr.nodesByQualName != nil {
		if n, ok := cr.nodesByQualName[qualName]; ok {
			return n
		}
	}
	return cr.graph.GetNodeByQualName(qualName)
}
