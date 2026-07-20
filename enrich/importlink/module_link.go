package importlink

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
)

// LinkModuleImports 遍历图中所有导入节点并生成外部模块依赖边。
func LinkModuleImports(g graph_store.Store, specs []manifest.Spec, ownModulePath string) int {
	if g == nil {
		return 0
	}
	return LinkModuleImportsIn(g, g.AllNodes(), specs, ownModulePath)
}

// LinkModuleImportsIn 为指定导入节点集合生成外部模块依赖边。
func LinkModuleImportsIn(g graph_store.Store, importNodes []*basetypes.Node, specs []manifest.Spec, ownModulePath string) int {
	if g == nil || len(specs) == 0 || len(importNodes) == 0 {
		return 0
	}
	specByPath, paths := moduleSpecIndex(specs)
	emitted := 0
	for _, node := range importNodes {
		if node == nil || node.Kind != basetypes.KindImport {
			continue
		}
		importPath, _ := node.Meta[basetypes.MetaPath].(string)
		if shouldSkipModuleImport(importPath, ownModulePath) {
			continue
		}
		matched := matchLongestPrefix(importPath, paths)
		if matched == "" {
			continue
		}
		spec := specByPath[matched]
		g.AddEdge(&basetypes.Edge{
			From:       node.ID,
			To:         manifest.ModuleNodeID(spec.Ecosystem, spec.Path, spec.Version),
			Kind:       basetypes.EdgeDependsOnModule,
			SourceFile: node.FilePath,
			Line:       node.StartLine,
			Origin:     basetypes.OriginASTResolved,
		})
		emitted++
	}
	return emitted
}

func moduleSpecIndex(specs []manifest.Spec) (map[string]manifest.Spec, []string) {
	specByPath := make(map[string]manifest.Spec, len(specs))
	paths := make([]string, 0, len(specs))
	for _, spec := range specs {
		if _, ok := specByPath[spec.Path]; ok {
			continue
		}
		specByPath[spec.Path] = spec
		paths = append(paths, spec.Path)
	}
	sort.Slice(paths, func(i, j int) bool {
		return len(paths[i]) > len(paths[j])
	})
	return specByPath, paths
}

func shouldSkipModuleImport(importPath, ownModulePath string) bool {
	if importPath == "" {
		return true
	}
	return ownModulePath != "" && (importPath == ownModulePath || strings.HasPrefix(importPath, ownModulePath+"/"))
}

func matchLongestPrefix(importPath string, candidates []string) string {
	for _, candidate := range candidates {
		if importPath == candidate || strings.HasPrefix(importPath, candidate+"/") {
			return candidate
		}
	}
	return ""
}
