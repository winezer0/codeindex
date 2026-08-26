package modulelink

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
)

// LinkModuleImports iterates over all import nodes in the graph and generates external module dependency edges.
func LinkModuleImports(ctx context.Context, g graph_store.ContextGraphWriter, specs []manifest.Spec, ownModulePath string) (int, error) {
	if g == nil {
		return 0, nil
	}
	importNodes, err := collectImportNodes(ctx, g)
	if err != nil {
		return 0, err
	}
	return LinkModuleImportsIn(ctx, g, importNodes, specs, ownModulePath)
}

// LinkModuleImportsIn generates external module dependency edges for the specified set of import nodes.
func LinkModuleImportsIn(ctx context.Context, g graph_store.ContextGraphWriter, importNodes []*basetypes.Node, specs []manifest.Spec, ownModulePath string) (int, error) {
	if g == nil || len(specs) == 0 || len(importNodes) == 0 {
		return 0, nil
	}
	specByPath, matcher := moduleSpecIndex(specs)
	targets, err := moduleTargetIndex(ctx, g)
	if err != nil {
		return 0, err
	}
	emitted := 0
	for _, node := range importNodes {
		if node == nil || node.Kind != basetypes.KindImport {
			continue
		}
		importPath, _ := node.Meta[basetypes.MetaPath].(string)
		if shouldSkipModuleImport(importPath, ownModulePath) {
			continue
		}
		matched := matcher.match(importPath)
		if matched == "" {
			continue
		}
		spec := specByPath[matched]
		target, ok := targets[moduleTargetKey{ecosystem: spec.Ecosystem, path: spec.Path, version: spec.Version, scopeID: node.ScopeID}]
		if !ok {
			return emitted, fmt.Errorf("modulelink: canonical module target not found for %s in scope %s", spec.Path, node.ScopeID)
		}
		if err := g.AddEdgeContext(ctx, &basetypes.Edge{
			From:       node.ID,
			To:         target,
			Kind:       basetypes.EdgeDependsOnModule,
			SourceFile: node.FilePath,
			Line:       node.StartLine,
			Origin:     basetypes.OriginASTResolved,
		}); err != nil {
			return emitted, err
		}
		emitted++
	}
	return emitted, nil
}

type moduleTargetKey struct {
	ecosystem string
	path      string
	version   string
	scopeID   string
}

func moduleTargetIndex(ctx context.Context, g graph_store.ContextReader) (map[moduleTargetKey]string, error) {
	modules, err := g.NodesByKindContext(ctx, basetypes.KindModule)
	if err != nil {
		return nil, err
	}
	targets := make(map[moduleTargetKey]string, len(modules))
	for _, node := range modules {
		if node == nil || node.ID == "" {
			continue
		}
		targets[moduleTargetKey{ecosystem: node.Language, path: node.PkgName, version: node.Version, scopeID: node.ScopeID}] = node.ID
	}
	return targets, nil
}

func moduleSpecIndex(specs []manifest.Spec) (map[string]manifest.Spec, modulePathMatcher) {
	specByPath := make(map[string]manifest.Spec, len(specs))
	paths := make([]string, 0, len(specs))
	for _, spec := range specs {
		if _, ok := specByPath[spec.Path]; ok {
			continue
		}
		specByPath[spec.Path] = spec
		paths = append(paths, spec.Path)
	}
	return specByPath, newModulePathMatcher(paths)
}

func shouldSkipModuleImport(importPath, ownModulePath string) bool {
	if importPath == "" {
		return true
	}
	return ownModulePath != "" && (importPath == ownModulePath || strings.HasPrefix(importPath, ownModulePath+"/"))
}

type modulePathMatcher struct {
	paths map[string]struct{}
}

// newModulePathMatcher builds a module path prefix matcher.
func newModulePathMatcher(candidates []string) modulePathMatcher {
	paths := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.Trim(candidate, "/")
		if candidate != "" {
			paths[candidate] = struct{}{}
		}
	}
	return modulePathMatcher{paths: paths}
}

// match returns the longest module path prefix for the given importPath.
func (m modulePathMatcher) match(importPath string) string {
	importPath = strings.Trim(importPath, "/")
	for importPath != "" {
		if _, ok := m.paths[importPath]; ok {
			return importPath
		}
		idx := strings.LastIndex(importPath, "/")
		if idx < 0 {
			break
		}
		importPath = importPath[:idx]
	}
	return ""
}
