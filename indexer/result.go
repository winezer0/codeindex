// Package indexer 实现基于 internal 工具包的代码函数分析索引器。
// 主要功能：代码函数/方法/调用关系索引、Coverage 域提取、Contract 提取、
// 增量索引、崩溃隔离解析、Trigram/向量搜索支持。
// 不含 clones（代码克隆检测）功能。
package indexer

import "github.com/winezer0/codeindex/resolver"

// IndexResult 记录一次索引操作的完整结果。
type IndexResult struct {
	// NodeCount 是本次索引生成的节点总数。
	NodeCount int `json:"node_count"`
	// EdgeCount 是本次索引生成的边总数。
	EdgeCount int `json:"edge_count"`
	// FileCount 是本次索引检测到的语言文件总数（包含已跳过的文件）。
	FileCount int `json:"file_count"`
	// EntryPointCount 是本次索引标记出的框架入口点数量。
	EntryPointCount int `json:"entry_point_count,omitempty"`
	// StaleFileCount 是增量索引中实际被重新索引的文件数，全量索引该字段为 0。
	StaleFileCount int `json:"stale_file_count,omitempty"`
	// FailedFiles 记录解析失败（即使重试后仍失败）的文件路径列表。
	// 这些文件的 mtime 不会被记录，下次增量索引将重试它们。
	FailedFiles []string `json:"failed_files,omitempty"`
	// QuarantinedFiles 是解析器崩溃隔离（crashpool）中被隔离的文件数。
	// 仅在启用崩溃隔离时有值。
	QuarantinedFiles int `json:"quarantined_files,omitempty"`
	// SkippedFiles 是因超过 MaxFileSize 或 MaxExtractMillis 而被跳过的文件数。
	SkippedFiles int `json:"skipped_files,omitempty"`
	// DeletedFileCount 是增量索引中被驱逐（磁盘已删除）的文件数。
	// 全量索引该字段为 0。
	DeletedFileCount int `json:"deleted_file_count,omitempty"`
	// DurationMs 是本次索引操作的耗时（毫秒）。
	DurationMs int64 `json:"duration_ms"`
	// Errors 记录每个解析失败文件的详细错误信息。
	Errors []IndexError `json:"errors,omitempty"`
	// RepoPrefix 是仓库前缀（多仓库模式下有值，单仓库模式为空）。
	RepoPrefix string `json:"repo_prefix,omitempty"`
	// Resolution 汇总非 import 关系的解析状态、来源和置信度分层。
	Resolution resolver.ResolutionReport `json:"resolution"`
}

// EdgeSanityViolated 报告一种"无边"的异常情况：
// 当索引观测到源文件并提取了符号节点，却产出了零条边时，返回 true。
// 即使只有一个函数的文件也会产出包含边，因此真实仓库只有在全局提取失败时才会触发此检查。
func (r *IndexResult) EdgeSanityViolated() bool {
	return r != nil && r.FileCount > 0 && r.NodeCount > 0 && r.EdgeCount == 0
}

// IndexError 记录单个文件的解析失败信息。
type IndexError struct {
	FilePath string `json:"file_path"`
	Error    string `json:"error"`
}
