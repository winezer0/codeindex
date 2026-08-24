package passes

import (
	"context"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GuardCrossPackageCalls checks and rolls back weak-confidence cross-package
// call edges that are not reachable via imports. Returns the number of rolled-back edges.
func GuardCrossPackageCalls(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	closure, err := buildImportClosure(ctx, g)
	if err != nil {
		return 0, err
	}
	if len(closure) == 0 {
		return 0, nil
	}
	rolledBack := 0
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, err
	}
	for e := range edges {
		if e == nil || basetypes.OriginScore(e.Origin) >= basetypes.OriginScore(basetypes.OriginASTResolved) || e.Origin == "" {
			continue
		}
		if !isBareNameTarget(e.To) {
			continue
		}
		callerFile, err := edgeCallerFile(ctx, g, e)
		if err != nil {
			return rolledBack, err
		}
		target, err := graph_store.ReadNodeStrict(ctx, g, e.To)
		if err != nil {
			return rolledBack, err
		}
		if callerFile == "" || target == nil || target.FilePath == "" {
			continue
		}
		if targetImportReachable(callerFile, target, closure) {
			continue
		}
		e.Origin = basetypes.OriginSpeculative
		if e.Meta == nil {
			e.Meta = make(map[string]any)
		}
		e.Meta[basetypes.MetaSpeculative] = true
		e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonCrossFileOrDynamic
		if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
			return rolledBack, err
		}
		rolledBack++
	}
	return rolledBack, nil
}

func buildImportClosure(ctx context.Context, g graph_store.ContextReader) (map[string]map[string]struct{}, error) {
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
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	for n := range nodes {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeImports)
	if err != nil {
		return nil, err
	}
	for e := range edges {
		if e.To == "" || isImportClosureExternalTarget(e.To) || isUnresolvedTarget(e.To) {
			continue
		}
		callerFile := e.SourceFile
		n, err := graph_store.ReadNodeStrict(ctx, g, e.From)
		if err != nil {
			return nil, err
		}
		if n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		target, err := graph_store.ReadNodeStrict(ctx, g, e.To)
		if err != nil {
			return nil, err
		}
		if target != nil && target.FilePath != "" {
			add(callerFile, filepath.Dir(target.FilePath))
		}
	}
	return closure, nil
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

func edgeCallerFile(ctx context.Context, g graph_store.ContextReader, e *basetypes.Edge) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, e.From)
	if err != nil {
		return "", err
	}
	if n != nil && n.FilePath != "" {
		return n.FilePath, nil
	}
	return e.SourceFile, nil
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
