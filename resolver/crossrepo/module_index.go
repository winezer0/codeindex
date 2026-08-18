package crossrepo

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// depModuleIndex maps (repo, modulePath) → contract nodes for Go-style dep:: resolution.
type depModuleIndex struct {
	byRepo map[string][]depModuleEntry
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// buildDepModuleIndex collects dep:: contract nodes per repo.
func buildDepModuleIndex(ctx context.Context, g graph_store.ContextReader) (*depModuleIndex, error) {
	idx := &depModuleIndex{byRepo: make(map[string][]depModuleEntry)}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindContract)
	if err != nil {
		return nil, err
	}
	for n := range nodes {
		if n == nil {
			continue
		}
		mp := extractModulePath(n.ID)
		if mp == "" || strings.Contains(mp, "::") {
			continue
		}
		repo := n.PkgName
		if repo == "" {
			repo = n.RepoPrefix
		}
		idx.byRepo[repo] = append(idx.byRepo[repo], depModuleEntry{
			modulePath: mp,
			node:       n,
		})
	}
	return idx, nil
}

// Lookup finds a module node by repo and import path.
func (idx *depModuleIndex) Lookup(repo, importPath string) *basetypes.Node {
	for _, entry := range idx.byRepo[repo] {
		if entry.modulePath == importPath || strings.HasPrefix(importPath, entry.modulePath+"/") {
			return entry.node
		}
	}
	return nil
}

func extractModulePath(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == basetypes.KindModule && tn.PkgName != "" {
		return tn.PkgName
	}
	return ""
}
