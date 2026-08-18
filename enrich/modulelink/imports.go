package modulelink

import (
	"context"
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
		if err := g.AddEdgeContext(ctx, &basetypes.Edge{
			From:       node.ID,
			To:         manifest.ModuleNodeID(spec.Ecosystem, spec.Path, spec.Version),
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
