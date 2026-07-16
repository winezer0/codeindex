// Package modules 包功能说明：
// 解析各类依赖清单文件，生成模块节点（KindModule）与依赖关联边（EdgeDependsOnModule）
// 支持通过图查询快速实现两类核心检索：
// 1. 查询当前代码仓库所依赖的全部外部包
// 2. 反向追溯指定版本包（如 lodash@4）被哪些文件引用
// 版本范围说明（v1 阶段）：
// 当前仅实现对 Go 语言 go.mod 依赖文件的解析支持
// 后续规划兼容其他生态依赖文件：package.json、pnpm-lock、requirements.txt、Cargo.toml 等
// 扫描器对外接口已做通用设计，新增文件类型无需改动上层调用逻辑
package modules

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Spec 表示从依赖清单文件中解析出的单条依赖项信息
// Indirect：对应 go.mod 里标注 // indirect 的间接依赖；
// 部分查询场景仅需筛选直接依赖，该字段会作为图节点的元数据一同挂载
type Spec struct {
	Ecosystem string // 所属生态：go / npm / pypi / pypi 等，v1 版本固定为 go
	Path      string // 模块路径 / 包名
	Version   string // 版本号，无指定版本则为空字符串
	Indirect  bool   // 是否为间接依赖
	Replace   string // go.mod replace 替换路径，无替换规则则为空
	Line      int    // 该依赖在清单文件中的行号（从1开始计数）
	Alias     string
	// Alias：包别名，主要用于 npm 别名依赖场景
	// 示例：声明 "shared": "npm:@acme/shared-lib@1.4.0"
	// 此时 Path = "shared"，Version 为原始 npm 版本串，Alias = "@acme/shared-lib"
	// 非别名依赖场景该字段为空
}

// moduleNodeID 生成模块节点的标准唯一标识
// 统一使用 module:: 作为前缀，专门用于标识公共外部依赖节点。
// 标识中会包含版本信息，例如不同仓库分别依赖 lodash@3 与 lodash@4 时，
// 会生成两个独立节点，便于后续开展版本差异相关查询分析。
func moduleNodeID(ecosystem, path, version string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(path),
		PkgName:    path,
		Language:   ecosystem,
		Version:    version,
		Source:     basetypes.SourceImport,
		IsResolved: true,
	}.ToNodeID()
}

// BuildGraphArtifacts 将解析完成的依赖列表转换为图结构对应的节点与关联边集合
// 节点会自动完成去重处理。由于图结构新增节点操作基于唯一标识具备幂等特性，
// 因此即便合并多个配置文件的数据，也能保证每一组（生态、路径、版本）组合仅生成一个节点。
//
// filePath：未添加前缀的配置文件路径，常见如 go.mod、pom.xml 等清单文件。
// 跨仓库命名空间由后续 applyPkgName 统一处理文件与模块之间的关联边，
// 模块自身唯一标识不追加仓库前缀。模块统一使用 module:: 虚拟前缀，
// 与导出器现有的 ext::、annotation:: 前缀规范保持一致。
func BuildGraphArtifacts(filePath string, specs []Spec) ([]*basetypes.Node, []*basetypes.Edge) {
	if len(specs) == 0 {
		return nil, nil
	}
	filePath = filepath.ToSlash(filePath)
	seen := make(map[string]struct{}, len(specs))
	nodes := make([]*basetypes.Node, 0, len(specs))
	edges := make([]*basetypes.Edge, 0, len(specs))
	for _, s := range specs {
		id := moduleNodeID(s.Ecosystem, s.Path, s.Version)
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			meta := map[string]any{
				"ecosystem": s.Ecosystem,
				"path":      s.Path,
				"version":   s.Version,
				"indirect":  s.Indirect,
			}
			if s.Replace != "" {
				meta["replace"] = s.Replace
			}
			nodes = append(nodes, &basetypes.Node{
				ID:       id,
				Kind:     basetypes.KindModule,
				Name:     shortName(s.Path),
				FilePath: filePath,
				Language: "go",
				Meta:     meta,
			})
		}
		edges = append(edges, &basetypes.Edge{
			From:       filePath,
			To:         id,
			Kind:       basetypes.EdgeDependsOnModule,
			SourceFile: filePath,
			Line:       s.Line,
			Origin:     basetypes.OriginASTResolved,
		})
	}
	return nodes, edges
}

// LinkImports 遍历图中所有导入类型节点，根据传入的依赖列表匹配对应模块节点，并生成依赖关联边
// 匹配规则采用最长路径前缀匹配：例如导入路径为 github.com/foo/bar/sub，
// 在无完全匹配项时，会匹配 github.com/foo/bar 这条依赖。函数最终返回本次生成的关联边总数。
//
// 主动跳过当前仓库内部包的导入引用，这类不属于外部依赖。
// 针对 Go 多版本模块（module/v2 形式），依旧遵循最长前缀匹配逻辑；
// 若配置文件同时声明 bar 与 bar/v2 两个版本，
// 则 import bar/v2/sub 会精准匹配到 bar/v2 对应的依赖项。
func LinkImports(g graph_store.Store, specs []Spec, ownModulePath string) int {
	if g == nil {
		return 0
	}
	return LinkImportsIn(g, g.AllNodes(), specs, ownModulePath)
}

// LinkImportsIn 为指定导入节点集合建立依赖关联，是限定作用域版本的导入关联函数
// 若在预热循环中全局遍历所有图节点，时间复杂度为 O(R · N)，
// 每解析一个仓库配置文件都需要遍历整张图的全部节点，效率较低。
// 多仓库场景下，调用方应传入当前仓库专属的导入类型节点
// （可通过仓库前缀筛选并按节点类型过滤获取），以此将单次执行复杂度控制在当前仓库规模内。
func LinkImportsIn(g graph_store.Store, importNodes []*basetypes.Node, specs []Spec, ownModulePath string) int {
	if g == nil || len(specs) == 0 || len(importNodes) == 0 {
		return 0
	}
	// 将依赖数据按路径构建索引，用于快速最长前缀匹配。
	// 规范的 go.mod 文件中不会出现同路径多条依赖的情况，此处做兼容防护：
	// 若存在重复路径，仅取第一条；后续图节点去重逻辑会统一处理版本冲突问题。
	specByPath := make(map[string]Spec, len(specs))
	paths := make([]string, 0, len(specs))
	for _, s := range specs {
		if _, ok := specByPath[s.Path]; ok {
			continue
		}
		specByPath[s.Path] = s
		paths = append(paths, s.Path)
	}
	// Sort longest first so the prefix scan picks the most specific
	// match without an O(n²) probe.
	sort.Slice(paths, func(i, j int) bool {
		return len(paths[i]) > len(paths[j])
	})

	emitted := 0
	for _, n := range importNodes {
		if n.Kind != basetypes.KindImport {
			continue
		}
		importPath, _ := n.Meta["path"].(string)
		if importPath == "" {
			continue
		}
		if ownModulePath != "" && (importPath == ownModulePath ||
			strings.HasPrefix(importPath, ownModulePath+"/")) {
			continue
		}
		matched := matchLongestPrefix(importPath, paths)
		if matched == "" {
			continue
		}
		spec := specByPath[matched]
		moduleID := moduleNodeID(spec.Ecosystem, spec.Path, spec.Version)
		g.AddEdge(&basetypes.Edge{
			From:       n.ID,
			To:         moduleID,
			Kind:       basetypes.EdgeDependsOnModule,
			SourceFile: n.FilePath,
			Line:       n.StartLine,
			Origin:     basetypes.OriginASTResolved,
		})
		emitted++
	}
	return emitted
}

// matchLongestPrefix 从候选路径列表中匹配最长前缀路径
// 匹配规则：完全相等，或当前路径为候选路径的子目录
// 要求候选列表已按路径长度降序排列，命中第一个匹配项即返回结果
func matchLongestPrefix(importPath string, candidates []string) string {
	for _, p := range candidates {
		if importPath == p {
			return p
		}
		if strings.HasPrefix(importPath, p+"/") {
			return p
		}
	}
	return ""
}

// shortName 提取模块路径中最后一段有效名称，用于简易列表展示的名称字段。
// 自动剔除路径末尾的主版本后缀 vN，例如 github.com/foo/bar/v2 最终返回 bar。
func shortName(path string) string {
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if isMajorVersionSegment(last) && len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return last
}

// isMajorVersionSegment 判断字符串是否为 Go 模块标准主版本后缀（v+数字格式）
// 规则：首字符必须为 v，后续所有字符均为数字，如 v1、v2、v10 等合法格式
func isMajorVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
