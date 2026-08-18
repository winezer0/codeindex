package importlink

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/basetypes"
)

func ResolveRelativeImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	snapshot, err := readImportSnapshot(ctx, g, true, false, true)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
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
		caller := snapshot.callers[e.From]
		if caller == nil || caller.FilePath == "" {
			continue
		}
		dir := filepath.Dir(caller.FilePath)
		resolvedPath := filepath.ToSlash(filepath.Join(dir, relPath))
		n := findFileNodeInNodes(snapshot.files, resolvedPath)
		if n != nil {
			batch = append(batch, graph_store.NewEdgeReindex(e, basetypes.EdgeKeyOf(e)))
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

func ResolveNPMImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	snapshot, err := readImportSnapshot(ctx, g, false, true, false)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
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
		mod := findModuleByNodes(snapshot.modules, pkgPath)
		if mod != nil {
			batch = append(batch, graph_store.NewEdgeReindex(e, basetypes.EdgeKeyOf(e)))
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

func ResolveWorkspaceImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	snapshot, err := readImportSnapshot(ctx, g, false, true, false)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
		if e == nil {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok || !strings.HasPrefix(importPath, "workspace:") {
			continue
		}
		name := strings.TrimPrefix(importPath, "workspace:")
		for _, n := range snapshot.modules {
			if n != nil && n.Name == name {
				batch = append(batch, graph_store.NewEdgeReindex(e, basetypes.EdgeKeyOf(e)))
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

func ResolveProjectInternalImports(ctx context.Context, g graph_store.ContextGraphWriter, idx *pkgindex.PackageIndex) (int, error) {
	if g == nil || idx == nil {
		return 0, nil
	}
	snapshot, err := readImportSnapshot(ctx, g, true, false, true)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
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
		callerNode := snapshot.callers[e.From]
		callerDir := ""
		if callerNode != nil && callerNode.FilePath != "" {
			callerDir = filepath.Dir(callerNode.FilePath)
		}
		if dir, ok := idx.Resolve(callerDir, importPath); ok {
			n := findFileNodeInDir(snapshot.files, dir)
			if n != nil {
				batch = append(batch, graph_store.NewEdgeReindex(e, basetypes.EdgeKeyOf(e)))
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

func ResolveGoModuleImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	snapshot, err := readImportSnapshot(ctx, g, false, true, false)
	if err != nil {
		return 0, err
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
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
		mod := findModuleByNodes(snapshot.modules, importPath)
		if mod != nil {
			batch = append(batch, graph_store.NewEdgeReindex(e, basetypes.EdgeKeyOf(e)))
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
