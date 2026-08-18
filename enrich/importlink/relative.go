package importlink

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/basetypes"
)

func ResolveRelativeImports(ctx context.Context, g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range graph_store.MustReadEdgesByKind(ctx, g, basetypes.EdgeImports) {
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
		caller := graph_store.MustReadNode(ctx, g, e.From)
		if caller == nil || caller.FilePath == "" {
			continue
		}
		dir := filepath.Dir(caller.FilePath)
		resolvedPath := filepath.ToSlash(filepath.Join(dir, relPath))
		if n := findFileNodeInGraph(ctx, g, resolvedPath); n != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = n.ID
			e.Confidence = 0.95
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved
		}
	}
	return resolved
}

func ResolveNPMImports(ctx context.Context, g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range graph_store.MustReadEdgesByKind(ctx, g, basetypes.EdgeImports) {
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
		if mod := findModuleByPath(ctx, g, pkgPath); mod != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = mod.ID
			e.Confidence = 0.9
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved
		}
	}
	return resolved
}

func ResolveWorkspaceImports(ctx context.Context, g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range graph_store.MustReadEdgesByKind(ctx, g, basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok || !strings.HasPrefix(importPath, "workspace:") {
			continue
		}
		name := strings.TrimPrefix(importPath, "workspace:")
		for n := range graph_store.MustReadNodesByKind(ctx, g, basetypes.KindModule) {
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
			return resolved
		}
	}
	return resolved
}

func ResolveProjectInternalImports(ctx context.Context, g graph_store.Store, idx *pkgindex.PackageIndex) int {
	if g == nil || idx == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range graph_store.MustReadEdgesByKind(ctx, g, basetypes.EdgeImports) {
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
		callerNode := graph_store.MustReadNode(ctx, g, e.From)
		callerDir := ""
		if callerNode != nil && callerNode.FilePath != "" {
			callerDir = filepath.Dir(callerNode.FilePath)
		}
		if dir, ok := idx.Resolve(callerDir, importPath); ok {
			if n := findFileInDir(ctx, g, dir); n != nil {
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
			return resolved
		}
	}
	return resolved
}

func ResolveGoModuleImports(ctx context.Context, g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range graph_store.MustReadEdgesByKind(ctx, g, basetypes.EdgeImports) {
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
		if mod := findModuleByPath(ctx, g, importPath); mod != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = mod.ID
			e.Confidence = 0.85
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved
		}
	}
	return resolved
}

func findFileNodeInGraph(ctx context.Context, g graph_store.Store, filePath string) *basetypes.Node {
	for n := range graph_store.MustReadNodesByKind(ctx, g, basetypes.KindFile) {
		if n != nil && (n.FilePath == filePath || n.ID == filePath) {
			return n
		}
	}
	return nil
}

func findFileInDir(ctx context.Context, g graph_store.Store, dir string) *basetypes.Node {
	if dir == "." || dir == "" {
		for n := range graph_store.MustReadNodesByKind(ctx, g, basetypes.KindFile) {
			if n != nil && n.FilePath != "" && !strings.Contains(n.FilePath, "/") {
				return n
			}
		}
	}
	prefix := dir + "/"
	for n := range graph_store.MustReadNodesByKind(ctx, g, basetypes.KindFile) {
		if n != nil && n.FilePath != "" {
			if n.FilePath == dir || strings.HasPrefix(n.FilePath, prefix) {
				return n
			}
		}
	}
	return nil
}
