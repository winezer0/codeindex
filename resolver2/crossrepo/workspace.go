package crossrepo

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// candidateWorkspaceID 从候选节点提取工作区标识。
func candidateWorkspaceID(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID
	}
	return n.PkgName
}

// CrossWorkspaceEligible 报告 sourceWS 是否被允许访问 targetWS 中的候选节点，
// 可选地受候选节点的 import path 约束。importPath == "" 表示"任意模块"
// （函数/方法调用——它们没有 import path，因此只检查工作区对声明）。
func CrossWorkspaceEligible(cr *CrossRepoResolver, sourceWS, targetWS, importPath string) bool {
	if sourceWS == targetWS {
		return true
	}
	if cr.crossWorkspaceLookup == nil {
		return true
	}
	rules := cr.crossWorkspaceLookup(sourceWS)
	for _, rule := range rules {
		if rule.Workspace != targetWS {
			continue
		}
		if importPath == "" {
			return true
		}
		for _, m := range rule.Modules {
			if m == importPath || strings.HasPrefix(importPath, m+"/") {
				return true
			}
		}
	}
	return false
}

// PickImportCandidate 为 import 选择最优的跨仓库文件候选：导入方自身工作区中的候选
// 直接胜出；否则使用跨工作区策略允许的第一个候选。
func PickImportCandidate(cr *CrossRepoResolver, callerWS, importPath string, candidates []*basetypes.Node) *basetypes.Node {
	for _, c := range candidates {
		if candidateWorkspaceID(c) == callerWS {
			return c
		}
	}
	for _, c := range candidates {
		if CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), importPath) {
			return c
		}
	}
	return nil
}

// PickQualNameCandidate 枚举所有与 qualName 共享的节点，优先返回调用方自身工作区
// 中的节点；其次返回跨工作区策略允许的第一个节点。
func PickQualNameCandidate(cr *CrossRepoResolver, callerWS, qualName string, single *basetypes.Node) *basetypes.Node {
	if single == nil || single.Name == "" {
		return nil
	}
	all := cr.Graph.FindNodesByNames([]string{single.Name})[single.Name]
	var cands []*basetypes.Node
	for _, c := range all {
		if c != nil && c.QualName == qualName {
			cands = append(cands, c)
		}
	}
	for _, c := range cands {
		if candidateWorkspaceID(c) == callerWS {
			return c
		}
	}
	for _, c := range cands {
		if CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), qualName) {
			return c
		}
	}
	return nil
}

// PreferSameWorkspaceFile 从一组同级的文件候选中选择与导入文件共享包管理器工作区
// 的候选。返回该候选，或 nil 表示无法消歧（调用方保持现有决胜逻辑）。
func PreferSameWorkspaceFile(cr *CrossRepoResolver, callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	return pickSameWorkspaceFile(cr.workspaceMembers, callerFile, candidates)
}

// pickSameWorkspaceFile 是 PreferSameWorkspaceFile 的共享实现体。
func pickSameWorkspaceFile(fn WorkspaceMembership, callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	if fn == nil || callerFile == "" || len(candidates) < 2 {
		return nil
	}
	callerWS := fn(callerFile)
	if callerWS == "" {
		return nil
	}
	var match *basetypes.Node
	for _, n := range candidates {
		if n == nil || n.Kind != basetypes.KindFile {
			continue
		}
		if fn(n.FilePath) != callerWS {
			continue
		}
		if match != nil {
			return nil
		}
		match = n
	}
	return match
}
