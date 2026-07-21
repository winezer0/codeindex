package resolver

import resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"

const (
	// ConfidenceExactTarget 表示同仓库结构化精确目标。
	ConfidenceExactTarget = resolverconfidence.ExactTarget
	// ConfidenceImportPath 表示 import path 与符号共同确定的目标。
	ConfidenceImportPath = resolverconfidence.ImportPath
	// ConfidenceReceiverType 表示 receiver type 确定的目标。
	ConfidenceReceiverType = resolverconfidence.ReceiverType
	// ConfidenceReachableImport 表示导入可达目录中的目标。
	ConfidenceReachableImport = resolverconfidence.ReachableImport
	// ConfidenceRepositoryFallback 表示仅由同仓库约束确定的目标。
	ConfidenceRepositoryFallback = resolverconfidence.RepositoryFallback
	// ConfidenceWorkspaceMatch 表示仅由同工作区约束确定的目标。
	ConfidenceWorkspaceMatch = resolverconfidence.WorkspaceMatch
	// ConfidenceSpeculative 表示带类型或语法提示的推测目标。
	ConfidenceSpeculative = resolverconfidence.Speculative
	// ConfidenceGlobalFallback 表示全局名称降级目标。
	ConfidenceGlobalFallback = resolverconfidence.GlobalFallback
)
