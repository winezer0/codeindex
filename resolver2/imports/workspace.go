package imports

import "github.com/winezer0/parser/basetypes"

// WorkspaceMembership 将图文件路径映射到拥有它的包管理器工作区。
// 单体仓库通常是包管理器工作区 —— 根清单（npm/yarn package.json、
// pnpm-workspace.yaml、Cargo.toml）声明一组成员包。
// 两个成员包可能合法地定义同名符号或包；当导入解析找到多个同名候选时，
// 解析器优先选择位于导入文件自身工作区中的那个。
//
// 给定仓库前缀的图文件路径，实现返回一个不透明的工作区标识符 ——
// 同一工作区中两个文件相等且跨工作区不同的任何稳定字符串。
// 当文件不属于任何检测到的工作区时返回 ""（纯仓库或每个成员目录之外的文件）；
// 调用方将 "" 视为"无工作区信号"并回退到现有的平局打破逻辑。
type WorkspaceMembership func(filePath string) string

// PickSameWorkspaceFile 从一组同等排序的文件候选中选取与导入文件共享包管理器工作区的那个。
// 返回该候选，当未安装工作区查找、导入方不属于任何工作区、
// 或零个/多个候选匹配导入方的工作区时返回 nil
//（歧义或空结果留给调用方现有的平局打破逻辑）。
//
// 这是名称冲突的同工作区优先规则：
// 当裸名 (`logger`) 的导入匹配两个不同工作区成员的目录时，
// 属于导入方自身工作区的成员胜出。
func PickSameWorkspaceFile(fn WorkspaceMembership, callerFile string, candidates []*basetypes.Node) *basetypes.Node {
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
