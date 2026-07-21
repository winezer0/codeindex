package passes

import (
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_store"
	resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"
	"github.com/winezer0/parser/basetypes"
)

// GuardCrossPackageCalls checks and rolls back weak-confidence cross-package
// call edges that are not reachable via imports. Returns the number of rolled-back edges.
func GuardCrossPackageCalls(g graph_store.Store) int {
	closure := buildImportClosure(g)
	if len(closure) == 0 {
		return 0
	}
	rolledBack := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil || e.Confidence >= resolverconfidence.StrongEvidence || e.Confidence == 0 {
			continue
		}
		if !isBareNameTarget(e.To) {
			continue
		}
		callerFile := edgeCallerFile(g, e)
		target := g.GetNode(e.To)
		if callerFile == "" || target == nil || target.FilePath == "" {
			continue
		}
		if targetImportReachable(callerFile, target, closure) {
			continue
		}
		e.Confidence = 0
		e.Origin = ""
		rolledBack++
	}
	return rolledBack
}

func buildImportClosure(g graph_store.Store) map[string]map[string]struct{} {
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
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e.To == "" || isImportClosureExternalTarget(e.To) || isUnresolvedTarget(e.To) {
			continue
		}
		callerFile := e.SourceFile
		if n := g.GetNode(e.From); n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		if target := g.GetNode(e.To); target != nil && target.FilePath != "" {
			add(callerFile, filepath.Dir(target.FilePath))
		}
	}
	return closure
}

func isImportClosureExternalTarget(target string) bool {
	targetNode := basetypes.ParseToNode(target)
	if targetNode.Name == "" && targetNode.PkgName == "" {
		return false
	}
	if !targetNode.IsResolved {
		return false
	}
	return targetNode.Ecosys != ""
}

func isBareNameTarget(target string) bool {
	targetNode := basetypes.ParseUnifiedNodeID(target)
	if targetNode.IsResolved || targetNode.Name == "" {
		return false
	}
	if targetNode.NodeKind != "" {
		return false
	}
	return true
}

func edgeCallerFile(g graph_store.Store, e *basetypes.Edge) string {
	if n := g.GetNode(e.From); n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}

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
