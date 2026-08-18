package importlink

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/basetypes"
)

func ResolveRelativeImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil {
			continue
		}
		relPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		if !strings.HasPrefix(relPath, "./") && !strings.HasPrefix(relPath, "../") {
			continue
		}
		caller, err := g.GetNodeContext(ctx, e.From)
		if err != nil {
			return resolved, err
		}
		if caller == nil || caller.FilePath == "" {
			continue
		}
		dir := filepath.Dir(caller.FilePath)
		resolvedPath := filepath.ToSlash(filepath.Join(dir, relPath))
		n, err := findFileNodeInGraph(ctx, g, resolvedPath)
		if err != nil {
			return resolved, err
		}
		if n != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = n.ID
			e.Confidence = 0.95
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func ResolveNPMImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil {
			continue
		}
		pkgPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		if strings.HasPrefix(pkgPath, ".") || strings.HasPrefix(pkgPath, "/") {
			continue
		}
		mod, err := findModuleByPath(ctx, g, pkgPath)
		if err != nil {
			return resolved, err
		}
		if mod != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = mod.ID
			e.Confidence = 0.9
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func ResolveWorkspaceImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	modules, err := g.NodesByKindContext(ctx, basetypes.KindModule)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok || !strings.HasPrefix(importPath, "workspace:") {
			continue
		}
		name := strings.TrimPrefix(importPath, "workspace:")
		for _, n := range modules {
			if n != nil && n.Name == name {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
				e.To = n.ID
				e.Confidence = 0.9
				e.Origin = basetypes.OriginASTResolved
				resolved++
				break
			}
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func ResolveProjectInternalImports(ctx context.Context, g graph_store.Store, idx *pkgindex.PackageIndex) (int, error) {
	if g == nil || idx == nil {
		return 0, nil
	}
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		if strings.HasPrefix(importPath, ".") || strings.HasPrefix(importPath, "/") {
			continue
		}
		callerNode, err := g.GetNodeContext(ctx, e.From)
		if err != nil {
			return resolved, err
		}
		callerDir := ""
		if callerNode != nil && callerNode.FilePath != "" {
			callerDir = filepath.Dir(callerNode.FilePath)
		}
		if dir, ok := idx.Resolve(callerDir, importPath); ok {
			n, err := findFileInDir(ctx, g, dir)
			if err != nil {
				return resolved, err
			}
			if n != nil {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
				e.To = n.ID
				e.Confidence = 0.85
				e.Origin = basetypes.OriginASTResolved
				resolved++
			}
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func ResolveGoModuleImports(ctx context.Context, g graph_store.Store) (int, error) {
	if g == nil {
		return 0, nil
	}
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeImports)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			continue
		}
		if strings.HasPrefix(importPath, ".") || strings.HasPrefix(importPath, "/") {
			continue
		}
		mod, err := findModuleByPath(ctx, g, importPath)
		if err != nil {
			return resolved, err
		}
		if mod != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = mod.ID
			e.Confidence = 0.85
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

func findFileNodeInGraph(ctx context.Context, g graph_store.Store, filePath string) (*basetypes.Node, error) {
	nodes, err := g.NodesByKindContext(ctx, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n != nil && (n.FilePath == filePath || n.ID == filePath) {
			return n, nil
		}
	}
	return nil, nil
}

func findFileInDir(ctx context.Context, g graph_store.Store, dir string) (*basetypes.Node, error) {
	nodes, err := g.NodesByKindContext(ctx, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	if dir == "." || dir == "" {
		for _, n := range nodes {
			if n != nil && n.FilePath != "" && !strings.Contains(n.FilePath, "/") {
				return n, nil
			}
		}
	}
	prefix := dir + "/"
	for _, n := range nodes {
		if n != nil && n.FilePath != "" {
			if n.FilePath == dir || strings.HasPrefix(n.FilePath, prefix) {
				return n, nil
			}
		}
	}
	return nil, nil
}
