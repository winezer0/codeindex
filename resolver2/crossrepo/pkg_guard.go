package crossrepo

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Cross-package name-match guard.
//
// The heuristic cascade in resolveFunctionCall / resolveMethodCall ends,
// for calls it can't pin precisely, in a name-only fallback. When the only
// candidate of that name lives in a package the caller never imports, that
// fallback manufactures a false edge.
//
// The guard runs once after the main resolution pass. For every weak-
// confidence edge, it checks whether the resolved target is import-
// reachable from the call site. When it is not, the edge is reverted to
// its pre-resolution UNRS:: target.

// GuardCrossPackageCallEdges inspects the reindex jobs produced by the
// just-completed resolution pass and reverts any weak-tier call/reference
// edge whose resolved target is not import-reachable from the caller.
// Returns the number of edges reverted.
func GuardCrossPackageCallEdges(g graph_store.Store, jobs []graph_store.EdgeReindex, closure map[string]map[string]struct{}) int {
	if len(jobs) == 0 {
		return 0
	}
	var provBatch []graph_store.EdgeProvenanceUpdate
	var reindexBatch []graph_store.EdgeReindex
	for i := range jobs {
		j := &jobs[i]
		if !IsCallLikeEdge(j.Edge.Kind) {
			continue
		}
		origin := j.Edge.Origin
		if origin == "" {
			origin = basetypes.OriginTierByEdge(j.Edge.Kind, j.Edge.Confidence, "")
		}
		if origin != basetypes.OriginTextMatched && origin != basetypes.OriginASTInferred {
			continue
		}
		if !IsBareNameCallTarget(j.OldTo) {
			continue
		}
		callerFile := edgeCallerFile(g, j.Edge)
		target := g.GetNode(j.Edge.To)
		if callerFile == "" || target == nil {
			continue
		}
		if targetImportReachable(callerFile, target, closure) {
			continue
		}
		oldResolved := j.Edge.To
		provBatch = append(provBatch, graph_store.EdgeProvenanceUpdate{Edge: j.Edge, NewOrigin: ""})
		j.Edge.To = j.OldTo
		j.Edge.Confidence = 0
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: j.Edge, OldTo: oldResolved})
	}
	if len(provBatch) > 0 {
		g.SetEdgeProvenanceBatch(provBatch)
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return len(reindexBatch)
}

// edgeCallerFile returns the file path of the node that owns the edge's
// From end.
func edgeCallerFile(g graph_store.Store, e *basetypes.Edge) string {
	if n := g.GetNode(e.From); n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}

// targetImportReachable reports whether target sits in a package the
// caller's file can see.
func targetImportReachable(callerFile string, target *basetypes.Node, closure map[string]map[string]struct{}) bool {
	if target.FilePath == "" {
		return true
	}
	callerDir := filepath.Dir(callerFile)
	targetDir := filepath.Dir(target.FilePath)
	if targetDir == callerDir {
		return true
	}
	dirs, ok := closure[callerFile]
	if !ok {
		return true
	}
	_, reachable := dirs[targetDir]
	return reachable
}

// BuildImportClosure maps each caller file path to the set of directories
// it can reach by import. Seeded with the file's own directory and extended
// with every resolved EdgeImports target's directory.
func BuildImportClosure(g graph_store.Store) map[string]map[string]struct{} {
	closure := make(map[string]map[string]struct{})
	add := func(file, dir string) {
		if file == "" || dir == "" {
			return
		}
		set := closure[file]
		if set == nil {
			set = make(map[string]struct{})
			closure[file] = set
		}
		set[dir] = struct{}{}
	}
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}
	var imports []*basetypes.Edge
	ids := make(map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if strings.HasPrefix(e.To, unresolvedPrefix) ||
			strings.HasPrefix(e.To, "ext::") ||
			basetypes.IsStdlibSource(e.To) ||
			strings.HasPrefix(e.To, "dep::") {
			continue
		}
		imports = append(imports, e)
		if e.From != "" {
			ids[e.From] = struct{}{}
		}
		if e.To != "" {
			ids[e.To] = struct{}{}
		}
	}
	if len(imports) == 0 {
		return closure
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	nodes := g.GetNodesByIDs(idList)
	for _, e := range imports {
		callerFile := e.SourceFile
		if n := nodes[e.From]; n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		if target := nodes[e.To]; target != nil && target.FilePath != "" {
			add(callerFile, filepath.Dir(target.FilePath))
		}
	}
	return closure
}
