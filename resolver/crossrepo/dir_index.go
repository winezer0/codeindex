package crossrepo

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// dirIndex maps repo-relative directory paths to file nodes within them.
// Built once per ResolveAll pass for O(1) directory lookups.
type dirIndex struct {
	byDir    map[string][]*basetypes.Node // dir path → file nodes
	lastComp map[string][]*basetypes.Node // last dir component → file nodes
}

// buildDirIndex constructs the directory index from file nodes in the graph.
func buildDirIndex(ctx context.Context, g graph_store.ContextReader) (*dirIndex, error) {
	idx := &dirIndex{
		byDir:    make(map[string][]*basetypes.Node),
		lastComp: make(map[string][]*basetypes.Node),
	}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	for n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		dir := canonicalGraphDir(n.FilePath)
		idx.byDir[dir] = append(idx.byDir[dir], n)
		comp := lastPathComp(dir)
		if comp != "" {
			idx.lastComp[comp] = append(idx.lastComp[comp], n)
		}
	}
	return idx, nil
}

// matchByDir finds file nodes whose directory matches the import path.
// Tries exact directory match first, then falls back to last-component match.
func (idx *dirIndex) matchByDir(importPath string) []*basetypes.Node {
	importPath = canonicalGraphPath(importPath)
	if hits := idx.byDir[importPath]; len(hits) > 0 {
		return hits
	}
	if hits := idx.lastComp[lastPathComp(importPath)]; len(hits) > 0 {
		return hits
	}
	return nil
}

// matchByFilePrefix finds file nodes whose path has the given prefix.
func (idx *dirIndex) matchByFilePrefix(prefix string) []*basetypes.Node {
	prefix = canonicalGraphPath(prefix)
	var out []*basetypes.Node
	for dir, nodes := range idx.byDir {
		if dir == prefix || strings.HasPrefix(dir, prefix+"/") {
			out = append(out, nodes...)
		}
	}
	return out
}

func lastPathComp(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}
