package resolver

import "github.com/winezer0/codeindex/parser/basetypes"

// WorkspaceMembership 将图文件路径映射到拥有它的包管理器工作区。一个 monorepo
// 通常是包管理器工作区——一个根清单（npm/yarn package.json、
// pnpm-workspace.yaml、Cargo.toml）声明了一组成员包。两个成员包可能合法地定义
// 同名的符号或包；当 import 解析找到若干同名候选时，resolver 优先选择位于导入
// 文件自身工作区中的那个。
//
// 给定一个仓库前缀的图文件路径，实现返回一个不透明的工作区标识符——任意稳定字符串，
// 对同一工作区内的两个文件相等，跨工作区则不等。当文件不属于任何已检测到的工作区
// （普通仓库，或位于每个成员目录之外的文件）时返回 ""；调用方将 "" 视为“无工作区
// 信号”并回退到既有的决胜逻辑。
//
// 该类型定义在 resolver 包内，使 resolver 对索引器或文件系统没有编译期依赖——
// 索引器构建一个具体实现（从磁盘读取工作区清单）并通过 SetWorkspaceMembership 注入。
type WorkspaceMembership func(filePath string) string

// SetWorkspaceMembership 安装用于消解同名 import 冲突的包管理器工作区查找。
// 传入 nil 即卸载。必须在 ResolveAll / ResolveFile 之前调用——resolver 不在趟
// 之间缓存任何工作区状态，因此趟进行中替换会与并行的 resolveEdge worker 产生竞态。
func (r *Resolver) SetWorkspaceMembership(fn WorkspaceMembership) {
	r.workspaceMembers = fn
}

// SetWorkspaceMembership 在跨仓库 resolver 上安装包管理器工作区查找。
// 契约与 Resolver 的同名方法一致。
func (cr *CrossRepoResolver) SetWorkspaceMembership(fn WorkspaceMembership) {
	cr.workspaceMembers = fn
}

// preferSameWorkspaceFile picks, from a set of equally-ranked file
// candidates, the one that shares the importing file's package-manager
// workspace. It returns that candidate, or nil when no workspace lookup
// is installed, the importer belongs to no workspace, or zero / more
// than one candidate matches the importer's workspace (an ambiguous or
// empty result is left to the caller's existing tie-break).
//
// This is the same-workspace-preference rule for a name collision:
// when an import of a bare name (`logger`) matches a directory in two
// different workspace members, the member that belongs to the
// importer's own workspace wins.
func (r *Resolver) preferSameWorkspaceFile(callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	return pickSameWorkspaceFile(r.workspaceMembers, callerFile, candidates)
}

// preferSameWorkspaceFile is the CrossRepoResolver counterpart — same
// rule, same contract.
func (cr *CrossRepoResolver) preferSameWorkspaceFile(callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	return pickSameWorkspaceFile(cr.workspaceMembers, callerFile, candidates)
}

// pickSameWorkspaceFile is the shared body of the two
// preferSameWorkspaceFile methods.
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
			// More than one candidate sits in the importer's
			// workspace — the workspace does not disambiguate, so
			// defer to the caller's existing tie-break.
			return nil
		}
		match = n
	}
	return match
}
