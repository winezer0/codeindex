package audit

// Auditor 漏洞查找工具的核心契约。
type Auditor interface {
	// ResolveNode 按名称或 ID 解析为 AuditNode。
	// 解析顺序：精确名 → 子串包含 → 节点 ID 直查。找不到返回错误。
	ResolveNode(nameOrID string) (AuditNode, error)

	// ResolveNodes 模糊解析多个候选（用于 Seed/Target 自动补全）。
	ResolveNodes(query string, limit int) ([]AuditNode, error)
}

// CallFlowAuditor 方法流审计：调用方/被调用方/调用链（P0 核心）。
// 基于 EdgeCalls 名称关联，不依赖类型推导，覆盖最全。
type CallFlowAuditor interface {
	// FindCallers 查找谁调用了 symbol（反向调用链）。
	// 返回的边携带 Tier/Origin，调用方可按 MinTier 过滤名称推断结果。
	FindCallers(symbol string, opts FindOptions) ([]AuditNode, error)

	// FindCallees 查找 symbol 调用了谁（正向调用链）。
	FindCallees(symbol string, opts FindOptions) ([]AuditNode, error)

	// FindCallChain 查找 from 到 to 的调用路径。
	FindCallChain(from, to string, opts FindOptions) ([]AuditPath, error)

	// FindCallersByDepth 反向 N 层调用方（不限定终点，展开调用方树）。
	FindCallersByDepth(symbol string, depth int, opts FindOptions) ([]AuditNode, error)
}

// DataFlowAuditor 数据流审计：参数流、返回值流、读写、污染链（P1 增强）。
// 准确度策略：名称关联优先，Tier 标记 heuristic 的边也返回，调用方按 MinTier 过滤。
type DataFlowAuditor interface {
	// FindTaintPath 污染传播路径：source→sink（污染流，数据流的使用方式）。
	// 跨函数经 EdgeArgOf（实参入）+ EdgeReturnsTo（返回出）桥接。
	// 返回路径每跳带 Tier，heuristic 跳需人工复核。
	FindTaintPath(source, sink string, opts FindOptions) ([]AuditPath, error)

	// FindArgFlow 实参到形参的数据流（EdgeArgOf）。
	FindArgFlow(callSite string, opts FindOptions) ([]AuditPath, error)

	// FindReturnFlow 被调用函数返回值的数据流（EdgeReturnsTo）。
	// 配合 AuditEdge.ReturnUsage 判断返回值是否被使用。
	FindReturnFlow(callSite string, opts FindOptions) ([]AuditPath, error)

	// FindReads 查找读取了 symbol 的函数（EdgeReads 反向）。
	FindReads(symbol string, opts FindOptions) ([]AuditNode, error)

	// FindWrites 查找写入了 symbol 的函数（EdgeWrites 反向）。
	FindWrites(symbol string, opts FindOptions) ([]AuditNode, error)

	// FindFullDataContext 函数的完整数据上下文（邻域 ValueFlow/ArgOf/ReturnsTo 汇总）。
	FindFullDataContext(funcName string, opts FindOptions) ([]AuditEdge, error)
}

// TypeHierarchyAuditor 类型层级审计：虚调用目标、实现面、继承链。
type TypeHierarchyAuditor interface {
	// FindImplementations 查找接口/抽象类型的所有实现。
	FindImplementations(iface string, opts FindOptions) ([]AuditNode, error)

	// FindOverrides 查找方法的重写链。
	FindOverrides(method string, opts FindOptions) ([]AuditNode, error)

	// FindAncestors 父类型链。
	FindAncestors(typeName string, opts FindOptions) ([]AuditNode, error)

	// FindDescendants 子类型链。
	FindDescendants(typeName string, opts FindOptions) ([]AuditNode, error)

	// ResolveVirtualCallTargets 虚调用可能目标集。
	ResolveVirtualCallTargets(callSite string, opts FindOptions) ([]AuditNode, error)
}

// AuditInspector 审计专用：死代码、热点、入口点、连通性。
type AuditInspector interface {
	FindDeadCode(opts FindOptions) ([]AuditNode, error)
	FindHotspots(limit int, opts FindOptions) ([]AuditNode, error)
	FindEntryPoints(opts FindOptions) ([]AuditNode, error)
	FindOrphanNodes(opts FindOptions) ([]AuditNode, error)
	FindUnresolvedTargets(opts FindOptions) ([]AuditNode, error)
	ConnectivityReport() (ConnectivityReport, error)
}

// ConnectivityReport 连通性健康报告。
type ConnectivityReport struct {
	TotalNodes       int            `json:"total_nodes"`
	TotalEdges       int            `json:"total_edges"`
	OrphanNodes      int            `json:"orphan_nodes"`
	UnresolvedByKind map[string]int `json:"unresolved_by_kind"`
	EntryPoints      int            `json:"entry_points"`
	DeadCode         int            `json:"dead_code"`
}

// RuleDrivenAuditor 规则驱动审计：解释 CallFlowRule 并执行批量方法流查询。
// 规则是查询参数的容器，不是引擎——执行仍走方法流 BFS。
type RuleDrivenAuditor interface {
	MatchCallFlow(rule CallFlowRule) (*RuleResult, error)
	MatchCallFlows(rules []CallFlowRule) (*AuditReport, error)
}
