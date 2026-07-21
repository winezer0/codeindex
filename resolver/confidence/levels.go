// Package confidence 定义 resolver 各解析证据层级的统一置信度。
package confidence

const (
	// ExactTarget 表示同仓库结构化精确目标。
	ExactTarget = 0.95
	// ImportPath 表示 import path 与符号共同确定的目标。
	ImportPath = 0.92
	// ReceiverType 表示 receiver type 确定的目标。
	ReceiverType = 0.90
	// ReachableImport 表示导入可达目录中的目标。
	ReachableImport = 0.85
	// StrongEvidence 表示契约或组合证据形成的强匹配目标。
	StrongEvidence = 0.80
	// RepositoryFallback 表示仅由同仓库约束确定的目标。
	RepositoryFallback = 0.70
	// WorkspaceMatch 表示仅由同工作区约束确定的目标。
	WorkspaceMatch = 0.60
	// Speculative 表示带类型或语法提示的推测目标。
	Speculative = 0.55
	// GlobalFallback 表示全局名称降级目标。
	GlobalFallback = 0.50
)
