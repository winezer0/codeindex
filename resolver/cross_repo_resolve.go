package resolver

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// resolveEdge dispatches one unresolved edge through the cross-repo
// resolution paths and, when the resolution lifted the To target,
// appends a re-bind job to batch instead of committing a per-edge
// ReindexEdge transaction. The caller flushes the accumulated batch
// after the whole pass via ReindexEdges so disk backends amortise
// the commit cost.
func (cr *CrossRepoResolver) resolveEdge(e *basetypes.Edge, stats *CrossRepoStats, batch *[]graph_store.EdgeReindex) {
	oldTo := e.To
	// UnresolvedName handles BOTH the bare `unresolved::X` and the
	// multi-repo `<repo>::unresolved::X` forms; a plain TrimPrefix only
	// strips the bare form, leaving prefixed stubs (which fix-1's widened
	// EdgesWithUnresolvedTarget now feeds this pass) with target=full-id —
	// so the lookup key matched no node and missed the per-pass name cache,
	// turning every prefixed stub into a futile per-edge FindNodesByName
	// scan. Mirrors the master Resolver.resolveEdge.
	target := repoutils.UnresolvedName(e.To)
	if target == "" {
		target = strings.TrimPrefix(e.To, unresolvedPrefix)
	}

	switch {
	case strings.HasPrefix(target, "import::"):
		cr.resolveImport(e, strings.TrimPrefix(target, "import::"), stats)
	case strings.HasPrefix(target, "*."):
		cr.resolveMethodCall(e, strings.TrimPrefix(target, "*."), stats)
	case e.Kind == basetypes.EdgeExtends || e.Kind == basetypes.EdgeImplements || e.Kind == basetypes.EdgeComposes:
		// Type-hierarchy edges never resolve to a function/method.
		// CrossRepoResolver has no type-only resolution path, and a
		// cross-repo supertype requires the child's file to import the
		// parent's repo — which would have let per-repo resolution
		// (or a precise import) land it already. Leave it unresolved
		// rather than let resolveFunctionCall match a coincidental
		// cross-repo function of the same name.
		stats.Unresolved++
	default:
		cr.resolveFunctionCall(e, target, stats)
		// Last-resort cross-daemon proxy-edge stitch: only when local
		// resolution left the edge unresolved, proxy-edge minting is on,
		// and a prober is wired. The evidence gate inside tryRemoteStitch
		// refuses to probe on a bare name.
		if e.To == oldTo && cr.edgesEnabled && cr.prober != nil {
			cr.tryRemoteStitch(e, target, stats)
		}
	}

	if e.To != oldTo {
		*batch = append(*batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
}

// callerRepoPrefix returns the RepoPrefix of the node that owns the edge's From field.
func (cr *CrossRepoResolver) callerRepoPrefix(e *basetypes.Edge) string {
	fromNode := cr.cachedGetNode(e.From)
	if fromNode != nil {
		return fromNode.RepoPrefix
	}
	return ""
}

func (cr *CrossRepoResolver) resolveFunctionCall(e *basetypes.Edge, funcName string, stats *CrossRepoStats) {
	candidates := cr.scopedCandidates(e, funcName)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerRepo := cr.callerRepoPrefix(e)
	callerWS := cr.callerWorkspaceID(e)
	reachable := cr.reachabilityChecker(e)

	// 1. Prefer same-repo match.
	for _, c := range candidates {
		if (c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod) &&
			c.RepoPrefix == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	// 2. Cross-repo fallback: first function/method match that clears
	// BOTH evidence gates —
	//   (a) import-reachability: the caller's file must actually import
	//       the candidate's repo. Without this, a bare name like `len`
	//       or `String` resolves to whichever repo sorts first.
	//   (b) workspace boundary: same-workspace cross-repo is allowed;
	//       cross-workspace requires a declared cross_workspace_deps
	//       entry covering the workspace pair.
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
			continue
		}
		if !reachable(c.RepoPrefix) {
			continue
		}
		if !cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.RepoPrefix]++
		return
	}

	stats.Unresolved++
}

func (cr *CrossRepoResolver) resolveImport(e *basetypes.Edge, importPath string, stats *CrossRepoStats) {
	callerRepo := cr.callerRepoPrefix(e)
	callerWS := cr.callerWorkspaceID(e)

	// npm-alias rewrite: see Resolver.resolveImport. Applied here too
	// so a JS/TS import of an alias key resolves cross-repo to a
	// locally-vendored real package when the per-repo pass left it
	// unresolved.
	importPath, npmAliased := rewriteNpmAliasImport(cr.npmAlias, e.SourceFile, importPath)

	// Look for a package node with matching qualified name.
	if node := cr.cachedGetNodeByQualName(importPath); node != nil {
		picked := node
		if !cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(picked), importPath) {
			// The qual-name index is single-valued, so a same-module
			// instance in the caller's own workspace (a worktree of the
			// imported module, tracked under its own prefix) can be
			// shadowed by a copy in another workspace. Enumerate every
			// node sharing this qual name and prefer the caller's
			// workspace before giving up.
			picked = cr.pickQualNameCandidate(callerWS, importPath, node)
		}
		if picked != nil {
			e.To = picked.ID
			if picked.RepoPrefix != callerRepo {
				e.CrossRepo = true
				stats.CrossRepoEdges++
				stats.ByRepo[picked.RepoPrefix]++
			}
			stats.Resolved++
			return
		}
		// A qual-name hit with no workspace-eligible instance falls
		// through to the directory-match scan below rather than bailing
		// straight to external.
	}

	// Look for file nodes whose directory matches the import path. Two
	// inverted indexes (built once per Resolve* pass) replace what used
	// to be an O(N) scan of the entire graph per import edge.
	//
	// 1. Exact dir match — `dirIndex[importPath]` covers the case where
	//    the import literally equals a known directory.
	// 2. Last-component match — `lastDirIndex[lastPathComponent(...)]`
	//    covers the common case where an import path is just a name
	//    (e.g. "logger") and any file under .../logger/ is a candidate.
	//
	// Falls back to a full graph scan if the indexes are unset (defensive
	// — only happens when resolveImport is called outside a Resolve* pass).
	// When a package-manager workspace lookup is installed every
	// same-repo candidate is collected so a same-named collision
	// across two workspace members can be resolved to the importer's
	// own workspace; otherwise the first same-repo hit short-circuits
	// the scan as before.
	collectAll := cr.workspaceMembers != nil
	var sameRepo *basetypes.Node
	var sameRepoAll, crossRepoAll []*basetypes.Node
	consider := func(n *basetypes.Node) {
		if n.Kind != basetypes.KindFile {
			return
		}
		if n.RepoPrefix == callerRepo {
			if sameRepo == nil {
				sameRepo = n
			}
			if collectAll {
				sameRepoAll = append(sameRepoAll, n)
			}
			return
		}
		// Cross-repo file candidate: require a precise import-path
		// suffix match. lastDirIndex / the full-scan fallback key on the
		// last path component only, so without this gate an import of
		// `.../tree-sitter-c/bindings/go` resolves to whichever
		// `*/bindings/go` directory sorts first. Collect every match so
		// the workspace-aware pick below can prefer the importer's own
		// workspace instead of the first one encountered.
		if dirMatchesImport(filepath.ToSlash(filepath.Dir(n.FilePath)), importPath) {
			crossRepoAll = append(crossRepoAll, n)
		}
	}
	stop := func() bool { return sameRepo != nil && !collectAll }
	if cr.dirIndex != nil {
		for _, n := range cr.dirIndex[importPath] {
			consider(n)
			if stop() {
				break
			}
		}
		if sameRepo == nil || collectAll {
			for _, n := range cr.lastDirIndex[lastPathComponent(importPath)] {
				consider(n)
				if stop() {
					break
				}
			}
		}
	} else {
		for n := range cr.graph.NodesByKind(basetypes.KindFile) {
			dir := filepath.ToSlash(filepath.Dir(n.FilePath))
			if strings.HasSuffix(dir, lastPathComponent(importPath)) || dir == importPath {
				consider(n)
				if stop() {
					break
				}
			}
		}
	}

	if sameRepo != nil {
		// Name-collision tie-break: prefer the same-repo file in the
		// importing file's own package-manager workspace.
		if ws := cr.preferSameWorkspaceFile(e.SourceFile, sameRepoAll); ws != nil {
			sameRepo = ws
		}
		e.To = sameRepo.ID
		stats.Resolved++
		return
	}
	// Cross-repo directory match: prefer a candidate in the caller's own
	// workspace, then any the cross-workspace policy permits. Never bail
	// on the first ineligible candidate — a same-workspace instance (a
	// worktree of the imported module tracked under its own prefix) may
	// appear later in the list.
	if picked := cr.pickImportCandidate(callerWS, importPath, crossRepoAll); picked != nil {
		e.To = picked.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[picked.RepoPrefix]++
		return
	}

	// No file node matched. Try the dep::<module> contract from the
	// caller's go.mod before giving up. The dep node lives in the
	// caller's own repo, so this is a same-repo edge.
	if depNode := cr.lookupDepModule(callerRepo, importPath); depNode != nil {
		e.To = depNode.ID
		stats.Resolved++
		return
	}

	// npm-alias sub-path: a rewritten import like `@acme/shared-lib/util`
	// addresses a path inside the real package — fall back to the
	// package node itself. See Resolver.resolveImport.
	if npmAliased {
		if pkg := npmPackagePrefix(importPath); pkg != "" {
			if node := cr.cachedGetNodeByQualName(pkg); node != nil &&
				cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(node), pkg) {
				e.To = node.ID
				if node.RepoPrefix != callerRepo {
					e.CrossRepo = true
					stats.CrossRepoEdges++
					stats.ByRepo[node.RepoPrefix]++
				}
				stats.Resolved++
				return
			}
		}
	}

	// External/unresolvable import.
	e.To = basetypes.ToNode{
		NodeKind:   basetypes.KindImport,
		Name:       importPath,
		Package:    importPath,
		Origin:     basetypes.OriginExt,
		IsResolved: true,
	}.ToString()
	stats.Unresolved++
}

func (cr *CrossRepoResolver) resolveMethodCall(e *basetypes.Edge, methodName string, stats *CrossRepoStats) {
	candidates := cr.scopedCandidates(e, methodName)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerRepo := cr.callerRepoPrefix(e)
	callerWS := cr.callerWorkspaceID(e)
	receiverType := edgeReceiverType(e)
	reachable := cr.reachabilityChecker(e)

	// If we have a type hint, try exact type match first.
	if receiverType != "" {
		// Same-repo + exact type.
		for _, c := range candidates {
			if c.Kind == basetypes.KindMethod &&
				c.RepoPrefix == callerRepo &&
				nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.95
				stats.Resolved++
				return
			}
		}
		// Cross-repo + exact type — bounded by the import-reachability
		// and workspace evidence gates.
		for _, c := range candidates {
			if c.Kind != basetypes.KindMethod || nodeReceiverType(c) != receiverType {
				continue
			}
			if !reachable(c.RepoPrefix) {
				continue
			}
			if !cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), "") {
				continue
			}
			e.To = c.ID
			e.CrossRepo = true
			e.Confidence = 0.85
			stats.Resolved++
			stats.CrossRepoEdges++
			stats.ByRepo[c.RepoPrefix]++
			return
		}
	}

	// Fallback: name-only matching (methods first, then functions for pkg.Func() calls).
	for _, c := range candidates {
		if c.Kind == basetypes.KindMethod && c.RepoPrefix == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindMethod {
			continue
		}
		if !reachable(c.RepoPrefix) {
			continue
		}
		if !cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.RepoPrefix]++
		return
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction && c.RepoPrefix == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction {
			continue
		}
		if !reachable(c.RepoPrefix) {
			continue
		}
		if !cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.RepoPrefix]++
		return
	}

	stats.Unresolved++
}
