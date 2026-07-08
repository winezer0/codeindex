// Package audit 定义漏洞查找能力的查询契约。
//
// 设计以方法流为核心（CallFlowAuditor，调用方/被调用方信息，基于 EdgeCalls
// 名称关联，最易实现最常用），数据流为增强（DataFlowAuditor，参数流/返回值流/
// 读写/污染链），污染流作为数据流的一种使用方式（FindTaintPath）。
//
// 准确度优先策略：当类型信息无法完全解析时，用名称信息生成调用/污染链并标记
// 准确度（Tier/Origin/ConfidenceLabel），宁可多报不可漏报。
//
// 结构体字段对齐 basetypes.Node/Edge 的审计相关子集，由 convert.go 提供互转。
package audit

import "github.com/winezer0/codeindex/parser/basetypes"

// AuditNode 是审计视角的节点引用，字段对齐 basetypes.Node 的审计相关子集。
// 排除代理节点字段（Origin/Stub/FetchedAt）与 MCP 填充字段（AbsoluteFilePath）。
type AuditNode struct {
	ID          string             `json:"id"`
	Kind        basetypes.NodeKind `json:"kind"`
	Name        string             `json:"name"`
	QualName    string             `json:"qual_name,omitempty"`
	FilePath    string             `json:"file_path"`
	StartLine   int                `json:"start_line"`
	EndLine     int                `json:"end_line,omitempty"`
	Language    string             `json:"language"`
	RepoPrefix  string             `json:"repo_prefix,omitempty"`
	WorkspaceID string             `json:"workspace_id,omitempty"`
	ProjectID   string             `json:"project_id,omitempty"`
	Meta        map[string]any     `json:"meta,omitempty"`
}

// AuditEdge 是审计视角的关联边，字段对齐 basetypes.Edge 的审计相关子集。
// 保留准确度字段（Tier/Origin/ConfidenceLabel）——这是准确度优先策略的载体。
type AuditEdge struct {
	From            string             `json:"from"`
	To              string             `json:"to"`
	Kind            basetypes.EdgeKind `json:"kind"`
	FilePath        string             `json:"file_path"`
	Line            int                `json:"line"`
	Origin          string             `json:"origin,omitempty"`
	Tier            string             `json:"tier,omitempty"`
	ConfidenceLabel string             `json:"confidence_label,omitempty"`
	CrossRepo       bool               `json:"cross_repo,omitempty"`
	Context         string             `json:"context,omitempty"`
	ReturnUsage     string             `json:"return_usage,omitempty"`
	Via             string             `json:"via,omitempty"`
	Alias           string             `json:"alias,omitempty"`
	Meta            map[string]any     `json:"meta,omitempty"`
}

// AuditPath 是审计路径：节点序列 + 边序列，每跳边携带准确度信息。
type AuditPath struct {
	Nodes []AuditNode `json:"nodes"`
	Edges []AuditEdge `json:"edges"`
}

// 准确度等级常量，用于 FindOptions.MinTier 过滤。
const (
	TierHeuristic = "heuristic"
	TierAST       = "ast"
	TierLSP       = "lsp"
)

// Severity 审计发现严重等级。
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// AuditCategory 审计发现类别。
type AuditCategory string

const (
	CategoryCallFlow     AuditCategory = "call-flow"
	CategoryDataFlow     AuditCategory = "data-flow"
	CategoryTaint        AuditCategory = "taint"
	CategoryReachability AuditCategory = "reachability"
	CategoryDeadCode     AuditCategory = "deadcode"
	CategoryVirtualCall  AuditCategory = "virtual-call"
)

// AuditFinding 单条审计发现。
type AuditFinding struct {
	Rule     string        `json:"rule"`
	Severity Severity      `json:"severity"`
	Category AuditCategory `json:"category"`
	Subject  AuditNode     `json:"subject"`
	Path     *AuditPath    `json:"path,omitempty"`
	MinTier  string        `json:"min_tier,omitempty"`
	Message  string        `json:"message"`
}

// FindOptions 查询通用参数。
type FindOptions struct {
	MaxDepth    int
	MaxNodes    int
	WorkspaceID string
	MinTier     string
}

// CallFlowRule 方法流审计规则。
//
// Seed/Target 为字符串形式，兼容人工规则与项目内符号（走 resolveNodeID 通用解析）。
// SeedPackage+SeedSymbol / TargetPackage+TargetSymbol 为结构化形式，专用于外部包函数：
// 适配器优先用 ResolveStub 按 StubRest==package::symbol 精确匹配存根节点，
// 消解同名歧义（避免项目内 Command 被误当 os/exec.Command 关联）。
// 结构化字段非空时优先走精确路径，失败再降级为字符串解析。
type CallFlowRule struct {
	Name          string `yaml:"name" json:"name"`
	Seed          string `yaml:"seed" json:"seed"`
	SeedPackage   string `yaml:"seed_package,omitempty" json:"seed_package,omitempty"`
	SeedSymbol    string `yaml:"seed_symbol,omitempty" json:"seed_symbol,omitempty"`
	Direction     string `yaml:"direction" json:"direction"`
	Target        string `yaml:"target" json:"target"`
	TargetPackage string `yaml:"target_package,omitempty" json:"target_package,omitempty"`
	TargetSymbol  string `yaml:"target_symbol,omitempty" json:"target_symbol,omitempty"`
	MaxDepth      int    `yaml:"max_depth" json:"max_depth"`
}

// RuleResult 单条规则执行结果。
type RuleResult struct {
	Rule  CallFlowRule `json:"rule"`
	Path  *AuditPath   `json:"path,omitempty"`
	Hit   bool         `json:"hit"`
	Error string       `json:"error,omitempty"`
}

// AuditReport 规则批量执行聚合报告。
type AuditReport struct {
	Findings []AuditFinding `json:"findings"`
	Results  []RuleResult   `json:"results"`
}
