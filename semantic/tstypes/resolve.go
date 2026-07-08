package tstypes

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// receiverTypeKinds 定义方法调用接收者允许匹配的节点类型集合：
// 方法仅挂载在类型定义、接口两类节点上。
var receiverTypeKinds = map[basetypes.NodeKind]bool{
	basetypes.KindType:      true,
	basetypes.KindInterface: true,
}

// resolveTypeNode 将裸类型名解析为图中的类型节点
// 解析优先级策略：
// 1. 优先查找当前文件内定义的类型；
// 2. 其次根据导入别名提示匹配跨文件类型；
// 3. 最后匹配仓库内全局唯一同名类型。
func (a *applier) resolveTypeNode(idx *fileIndex, name string) *basetypes.Node {
	return a.resolveNodeOfKinds(idx, name, idx.types, receiverTypeKinds)
}

// resolveSuperNode 基于语言规范扩展的父类节点类型集合做名称解析，逻辑流程与 resolveTypeNode 完全一致
func (a *applier) resolveSuperNode(idx *fileIndex, name string) *basetypes.Node {
	return a.resolveNodeOfKinds(idx, name, idx.superTypes, a.supertypeKinds())
}

// resolveNodeOfKinds 通用名称解析底层实现，统一封装「当前文件查找 → 导入提示匹配 → 全局唯一匹配」三段式逻辑
func (a *applier) resolveNodeOfKinds(idx *fileIndex, name string, sameFile map[string]*basetypes.Node, kinds map[basetypes.NodeKind]bool) *basetypes.Node {
	if name == "" {
		return nil
	}
	// 第一步：优先查找当前文件内定义的同名节点
	if n, ok := sameFile[name]; ok {
		return n
	}
	// 第二步：查询仓库内所有符合类型约束的同名候选节点
	candidates := a.typeCandidates(idx, name, kinds)
	if len(candidates) == 0 {
		return nil
	}
	// 第三步：存在导入别名路径提示，按导入路径过滤候选
	if hint, ok := idx.imports[name]; ok && hint != "" {
		var matched []*basetypes.Node
		for _, c := range candidates {
			if importMatches(c.FilePath, c.RepoPrefix, hint, idx.facts.file) {
				matched = append(matched, c)
			}
		}
		if len(matched) == 1 {
			return matched[0]
		}
		return nil
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
}

// typeCandidates 查找当前仓库内，名称匹配、节点类型匹配、语言匹配的全部候选节点
func (a *applier) typeCandidates(idx *fileIndex, name string, kinds map[basetypes.NodeKind]bool) []*basetypes.Node {
	var raw []*basetypes.Node
	if idx.facts.repoPrefix != "" {
		raw = a.g.FindNodesByNameInRepo(name, idx.facts.repoPrefix)
	} else {
		raw = a.g.FindNodesByName(name)
	}
	lang := a.languageSet()
	var out []*basetypes.Node
	for _, c := range raw {
		if !kinds[c.Kind] {
			continue
		}
		if !lang[c.Language] {
			continue
		}
		out = append(out, c)
	}
	return out
}

// languageSet 构建当前语言规范支持的语言集合，用于过滤非目标语言节点
func (a *applier) languageSet() map[string]bool {
	set := make(map[string]bool, len(a.spec.Languages))
	for _, l := range a.spec.Languages {
		set[l] = true
	}
	return set
}

// importMatches 判断候选类型文件路径是否与导入路径提示匹配
func importMatches(candidateFile, candidatePrefix, hint, importerFile string) bool {
	cand := strings.TrimSuffix(candidateFile, filepath.Ext(candidateFile))
	if candidatePrefix != "" {
		cand = strings.TrimPrefix(cand, candidatePrefix+"/")
	}
	if strings.HasPrefix(hint, "./") || strings.HasPrefix(hint, "../") {
		base := importerFile
		if i := strings.LastIndex(base, "/"); i >= 0 {
			base = base[:i]
		} else {
			base = ""
		}
		resolved := filepath.ToSlash(filepath.Join(base, hint))
		return cand == resolved || cand == resolved+"/index"
	}
	hint = strings.Trim(hint, "/")
	if hint == "" {
		return false
	}
	return pathSegSuffix(cand, hint) ||
		pathSegSuffix(cand, hint+"/__init__") ||
		pathSegSuffix(cand, hint+"/mod")
}

// pathSegSuffix 判断目标路径 cand 是否等于 want，或以 "/want" 作为完整路径分段后缀
func pathSegSuffix(cand, want string) bool {
	return cand == want || strings.HasSuffix(cand, "/"+want)
}

// methodOn 在指定类型节点及其继承链上查找同名方法
func (a *applier) methodOn(typeNode *basetypes.Node, method string, depth int) *basetypes.Node {
	if typeNode == nil || depth > extendsWalkDepth {
		return nil
	}
	var fromIDs []string
	for _, e := range a.g.GetInEdges(typeNode.ID) {
		if e.Kind == basetypes.EdgeMemberOf {
			fromIDs = append(fromIDs, e.From)
		}
	}
	var matches []*basetypes.Node
	if len(fromIDs) > 0 {
		for _, n := range a.g.GetNodesByIDs(fromIDs) {
			if n.Kind == basetypes.KindMethod && n.Name == method {
				matches = append(matches, n)
			}
		}
	}
	switch len(matches) {
	case 1:
		return matches[0]
	case 0:
		for _, e := range a.g.GetOutEdges(typeNode.ID) {
			if e.Kind != basetypes.EdgeExtends || basetypes.IsUnresolvedTarget(e.To) {
				continue
			}
			parent := a.g.GetNode(e.To)
			if parent == nil || (parent.Kind != basetypes.KindType && parent.Kind != basetypes.KindInterface) {
				continue
			}
			if m := a.methodOn(parent, method, depth+1); m != nil {
				return m
			}
		}
	}
	return nil
}

// callableReturnType 根据调用函数裸名称解析其标准化返回类型名
func (a *applier) callableReturnType(idx *fileIndex, callee string) string {
	var match *basetypes.Node
	for _, n := range idx.funcs {
		if n.Name == callee {
			if match != nil {
				return ""
			}
			match = n
		}
	}
	if match == nil {
		var raw []*basetypes.Node
		if idx.facts.repoPrefix != "" {
			raw = a.g.FindNodesByNameInRepo(callee, idx.facts.repoPrefix)
		} else {
			raw = a.g.FindNodesByName(callee)
		}
		lang := a.languageSet()
		for _, c := range raw {
			if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
				continue
			}
			if !lang[c.Language] {
				continue
			}
			if match != nil {
				return ""
			}
			match = c
		}
	}
	if match == nil || match.Meta == nil {
		return ""
	}
	rt, _ := match.Meta["return_type"].(string)
	return a.spec.Normalize(rt)
}
