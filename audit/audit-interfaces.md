# internal/audit 审计查询接口设计

> 漏洞查找能力的接口契约包。以**方法流为核心**（调用方/被调用方信息，最易实现最常用），数据流为增强（基于名称关联 + 准确度标记，不依赖精准类型推导），污染流作为数据流的一种使用方式。query 是首个实现；其他工具实现同套接口即可被审计上层复用。
>
> 本文取代 [new-query-impl.md §15](../internal/query/new-query-impl.md) 的抽象 `NodeRef` 设计——改用字段对齐 basetypes 的独立类型，并提供互转工具函数。

---

## 1. 设计目标与原则

### 1.1 三层需求与优先级

| 优先级 | 需求 | 承载接口 | 实现难度 | 说明 |
|---|---|---|---|---|
| **P0 核心** | 方法流 | `CallFlowAuditor` | 低 | 调用方/被调用方/调用链，基于 EdgeCalls 名称关联，最常用 |
| **P1 增强** | 数据流 | `DataFlowAuditor` | 中 | 在方法流基础上增强：参数流、返回值流、读写、污染链 |
| P1 使用方式 | 污染流 | `DataFlowAuditor.FindTaintPath` | — | 污染流是数据流的一种使用方式（source→sink），不单列接口 |

**方法流为何是核心**：
- 调用方/被调用方信息是审计最高频查询（"谁调用了危险函数""入口调用了谁"），都能用方法流描述。
- 方法流基于 `EdgeCalls` 名称关联，无需类型推导，实现最简单、覆盖最全。
- 数据流/污染流在方法流之上增强，不是替代。

### 1.2 准确度优先策略（关键）

**问题**：返回值类型、参数类型在部分语言/项目下无法完全解析。若用太精准的边分析方案（强依赖类型推导），会导致很多符合条件的边被忽视。

**策略**：**用名称信息生成调用/污染链 + 标记准确度**，而非要求精准类型才建边。

- **名称关联优先**：只要调用点名称能匹配，就生成方法流/数据流边，不因类型信息缺失而漏边。
- **准确度标记**：每条边携带准确度信息（复用 basetypes.Edge 的 `Tier`/`Origin`/`ConfidenceLabel` 字段）：
  - `ast_resolved`/`lsp_resolved`（Tier=ast/lsp）：精准解析，类型信息完整
  - `ast_inferred`（Tier=heuristic）：名称推断，类型信息不全
- **查询时过滤**：`FindOptions.MinTier` 让调用方按需过滤——要全量结果时不过滤，要高置信时过滤到 ast/lsp。
- **报告透传**：`AuditEdge` 保留 Tier/Origin/ConfidenceLabel 字段，审计报告标注每跳准确度，审计人员自行判断。

**为何不追求精准**：审计场景宁可多报（人工复核）不可漏报（漏掉真实漏洞）。名称关联 + 准确度标记让"宁可多报"与"可信度可见"兼得。

### 1.3 危险函数是"用户定义的查询目标"，不是独立能力

"什么是危险函数"由用户定义，审计动作 = 以这些符号为 Seed/Target 喂给方法流/数据流查询接口。提供 `internal/audit/dangerous/` 子包内置各语言常见危险函数清单作为便利增强。

### 1.4 设计原则

- **独立类型，字段对齐 basetypes**：`AuditNode`/`AuditEdge` 在 audit 包内独立定义，字段从 basetypes.Node/Edge 选取审计相关子集（含准确度字段）。
- **转换工具函数同包提供**：`NodeToAudit`/`EdgeToAudit` 及反向函数，让 query 适配层零映射负担。
- **按审计场景分组接口**：方法流为核心接口，数据流为增强接口，类型层级/审计专用/规则驱动为辅助。
- **零业务逻辑**：接口只定义查询契约，实现由 adapter 完成。audit 包不含 BFS、不含 SQL、不含图遍历。

**依赖边界**：
- `internal/audit` **不依赖** graph_store/parser/query 任何包（纯类型 + 接口 + 转换函数）
- 转换函数签名引用 basetypes，因此 audit 包**仅在 convert.go 上** import `internal/parser/basetypes`；interfaces.go/types.go 零下游依赖
- `internal/audit/dangerous/` 仅 import 父包 audit（用 `audit.CallFlowRule` 类型）
- `query/auditAdapter.go` 依赖 audit + basetypes + query.Engine

---

## 2. 数据流在代码审计中的作用

> 用户问题："帮我描述一下数据流在代码审计中的作用。不是（只）需要方法（流）也是够用的。"
> 答：方法流够用于"谁调用谁"的调用关系审计；但涉及"数据如何流动"的漏洞（污点类）必须数据流。两者互补，非替代。

### 2.1 方法流能做什么（够用场景）

- **调用关系审计**：危险函数被谁调用、入口调用面、可达性（handler→sink 是否连通）。
- **死代码/热点**：无入边节点、高影响节点。
- **跨仓库调用**：跨仓库审计边界。

这些场景只需"谁调用谁"的拓扑关系，方法流完全够用。

### 2.2 数据流不可替代的场景（必须数据流）

| 漏洞类型 | 数据流作用 | 例子 |
|---|---|---|
| **污点注入**（命令注入/SQL 注入/XSS/路径穿越） | 追踪用户输入如何流到危险 sink | `req.URL.Query("cmd")` → `exec.Command(cmd)` 的污染路径 |
| **敏感数据泄露** | 追踪敏感数据如何流到输出 | `os.Getenv("SECRET")` → `http.Write(secret)` |
| **返回值未检查** | 判断返回值是否被使用 | `os.Open()` 返回 err 未检查（配合 `EdgeReturnsTo.ReturnUsage=discarded`） |
| **参数污染/篡改** | 追踪实参如何流入被调用函数 | 用户输入作为参数传入 `db.Query()` |
| **跨函数数据传播** | 跨函数经参数/返回值桥接 | A 函数返回值 → B 函数参数 → sink |

### 2.3 数据流的审计价值

1. **证明漏洞可达**：方法流只证明"调用关系存在"，数据流证明"恶意数据真能流到 sink"。审计结论的可信度差异巨大。
2. **减少误报**：方法流报告"handler 调用了 exec.Command"，但若数据流证明中间有过滤/转义，则非漏洞。数据流是降噪关键。
3. **发现隐式传播**：返回值赋值、链式调用、容器传递等隐式数据流，方法流看不出，数据流能揭示。
4. **修复完整性核查**：数据流路径标注每跳，修复后可验证路径是否断开。

### 2.4 本设计的数据流定位

- **基于方法流增强**：数据流边（EdgeValueFlow/EdgeArgOf/EdgeReturnsTo）在方法流（EdgeCalls）之上补充。
- **名称关联 + 准确度**：类型不全时用名称生成数据流边，Tier 标记 heuristic，审计人员按准确度判断。
- **污染流是数据流使用方式**：`FindTaintPath(source, sink)` = 沿数据流边 + 方法流边 BFS，找 source→sink 路径，是数据流接口的一个方法，不单列。

---

## 3. 结构体设计（types.go）

### 3.1 AuditNode（对齐 basetypes.Node 审计相关字段）

```go
package audit

import "internal/parser/basetypes"

// AuditNode 是审计视角的节点引用，字段对齐 basetypes.Node 的审计相关子集。
// 排除代理节点字段（Origin/Stub/FetchedAt）与 MCP 填充字段（AbsoluteFilePath）。
type AuditNode struct {
    ID          string             `json:"id"`
    Kind        basetypes.NodeKind `json:"kind"`          // function/method/type/interface...
    Name        string             `json:"name"`
    QualName    string             `json:"qual_name,omitempty"`    // 限定名，定位符号
    FilePath    string             `json:"file_path"`
    StartLine   int                `json:"start_line"`
    EndLine     int                `json:"end_line,omitempty"`
    Language    string             `json:"language"`
    RepoPrefix  string             `json:"repo_prefix,omitempty"`  // 跨仓库审计
    WorkspaceID string             `json:"workspace_id,omitempty"` // 图谱隔离
    ProjectID   string             `json:"project_id,omitempty"`   // 二级隔离
    Meta        map[string]any     `json:"meta,omitempty"`         // entry_point 等审计标记
}
```

### 3.2 AuditEdge（对齐 basetypes.Edge，含准确度字段）

```go
// AuditEdge 是审计视角的关联边，字段对齐 basetypes.Edge 的审计相关子集。
// 保留准确度字段（Tier/Origin/ConfidenceLabel）——这是 §1.2 准确度优先策略的载体。
type AuditEdge struct {
    From            string             `json:"from"`
    To              string             `json:"to"`
    Kind            basetypes.EdgeKind `json:"kind"`
    FilePath        string             `json:"file_path"`
    Line            int                `json:"line"`
    Origin          string             `json:"origin,omitempty"`           // ast_resolved/lsp_resolved/ast_inferred
    Tier            string             `json:"tier,omitempty"`             // ast/lsp/heuristic，准确度等级
    ConfidenceLabel string             `json:"confidence_label,omitempty"` // 准确度文本标签
    CrossRepo       bool               `json:"cross_repo,omitempty"`      // 跨仓库调用标记
    Context         string             `json:"context,omitempty"`          // 污点分析：引用角色
    ReturnUsage     string             `json:"return_usage,omitempty"`     // 污点分析：返回值使用
    Via             string             `json:"via,omitempty"`              // 合成边来源
    Alias           string             `json:"alias,omitempty"`            // 别名
    Meta            map[string]any     `json:"meta,omitempty"`
}
```

**准确度字段说明**（§1.2 策略载体）：
| 字段 | 取值 | 审计含义 |
|---|---|---|
| Tier | `ast`/`lsp` | 精准解析，类型信息完整，高置信 |
| Tier | `heuristic` | 名称推断，类型不全，需人工复核 |
| Origin | `ast_resolved`/`lsp_resolved`/`ast_inferred` | 解析来源细分 |
| ConfidenceLabel | 文本 | 对外展示用的准确度描述 |

### 3.3 路径与发现

```go
// AuditPath 是审计路径：节点序列 + 边序列，每跳边携带准确度信息。
type AuditPath struct {
    Nodes []AuditNode `json:"nodes"`   // 有序节点序列
    Edges []AuditEdge `json:"edges"`   // 每跳对应的边（len = len(Nodes)-1）
}

// MinTier 准确度等级常量（用于 FindOptions.MinTier 过滤）
const (
    TierHeuristic = "heuristic"  // 名称推断，最低准确度
    TierAST       = "ast"        // AST 解析
    TierLSP       = "lsp"        // LSP 解析，最高准确度
)

// Severity 审计发现严重等级
type Severity string

const (
    SeverityInfo     Severity = "info"
    SeverityLow      Severity = "low"
    SeverityMedium   Severity = "medium"
    SeverityHigh     Severity = "high"
    SeverityCritical Severity = "critical"
)

// AuditCategory 审计发现类别
type AuditCategory string

const (
    CategoryCallFlow  AuditCategory = "call-flow"   // 方法流发现
    CategoryDataFlow  AuditCategory = "data-flow"   // 数据流发现
    CategoryTaint     AuditCategory = "taint"       // 污染流发现（数据流使用方式）
    CategoryReachability AuditCategory = "reachability"
    CategoryDeadCode  AuditCategory = "deadcode"
    CategoryVirtualCall AuditCategory = "virtual-call"
)

// AuditFinding 单条审计发现
type AuditFinding struct {
    Rule     string        `json:"rule"`
    Severity Severity      `json:"severity"`
    Category AuditCategory `json:"category"`
    Subject  AuditNode     `json:"subject"`
    Path     *AuditPath    `json:"path,omitempty"`     // 路径每跳带准确度
    MinTier  string        `json:"min_tier,omitempty"`  // 路径最低准确度（heuristic 路径需标注）
    Message  string        `json:"message"`
}
```

### 3.4 查询参数与报告

```go
// FindOptions 查询通用参数
type FindOptions struct {
    MaxDepth    int    // 0=默认上限
    MaxNodes    int    // 0=无限制
    WorkspaceID string // 空隔离，空=默认工作空间
    MinTier     string // 准确度下限：lsp/ast/heuristic，空=不限（返回全部含名称推断边）
}

// CallFlowRule 方法流审计规则
type CallFlowRule struct {
    Name      string `yaml:"name" json:"name"`
    Seed      string `yaml:"seed" json:"seed"`
    Direction string `yaml:"direction" json:"direction"` // forward/backward/both
    Target    string `yaml:"target" json:"target"`
    MaxDepth  int    `yaml:"max_depth" json:"max_depth"`
}

// RuleResult 单条规则执行结果
type RuleResult struct {
    Rule  CallFlowRule `json:"rule"`
    Path  *AuditPath   `json:"path,omitempty"`
    Hit   bool         `json:"hit"`
    Error string       `json:"error,omitempty"`
}

// AuditReport 规则批量执行聚合报告
type AuditReport struct {
    Findings []AuditFinding `json:"findings"`
    Results  []RuleResult   `json:"results"`
}
```

---

## 4. 转换工具函数（convert.go）

audit 包提供 audit↔basetypes 互转函数，准确度字段一并透传。

```go
package audit

import "internal/parser/basetypes"

// NodeToAudit 把 basetypes.Node 转为 AuditNode（选取审计相关字段）。
func NodeToAudit(n *basetypes.Node) AuditNode {
    if n == nil {
        return AuditNode{}
    }
    return AuditNode{
        ID:          n.ID,
        Kind:        n.Kind,
        Name:        n.Name,
        QualName:    n.QualName,
        FilePath:    n.FilePath,
        StartLine:   n.StartLine,
        EndLine:     n.EndLine,
        Language:    n.Language,
        RepoPrefix:  n.RepoPrefix,
        WorkspaceID: n.WorkspaceID,
        ProjectID:   n.ProjectID,
        Meta:        n.Meta,
    }
}

// NodesToAudit 批量转换。
func NodesToAudit(ns []*basetypes.Node) []AuditNode {
    out := make([]AuditNode, 0, len(ns))
    for _, n := range ns {
        out = append(out, NodeToAudit(n))
    }
    return out
}

// EdgeToAudit 把 basetypes.Edge 转为 AuditEdge，准确度字段（Tier/Origin/ConfidenceLabel）一并透传。
func EdgeToAudit(e *basetypes.Edge) AuditEdge {
    if e == nil {
        return AuditEdge{}
    }
    return AuditEdge{
        From:            e.From,
        To:              e.To,
        Kind:            e.Kind,
        FilePath:        e.FilePath,
        Line:            e.Line,
        Origin:          e.Origin,
        Tier:            e.Tier,
        ConfidenceLabel: e.ConfidenceLabel,
        CrossRepo:       e.CrossRepo,
        Context:         e.Context,
        ReturnUsage:     e.ReturnUsage,
        Via:             e.Via,
        Alias:           e.Alias,
        Meta:            e.Meta,
    }
}

// EdgesToAudit 批量转换。
func EdgesToAudit(es []*basetypes.Edge) []AuditEdge {
    out := make([]AuditEdge, 0, len(es))
    for _, e := range es {
        out = append(out, EdgeToAudit(e))
    }
    return out
}

// AuditNodeToBase 反向转换。代理节点字段不回填。
func AuditNodeToBase(a AuditNode) *basetypes.Node {
    return &basetypes.Node{
        ID:          a.ID,
        Kind:        a.Kind,
        Name:        a.Name,
        QualName:    a.QualName,
        FilePath:    a.FilePath,
        StartLine:   a.StartLine,
        EndLine:     a.EndLine,
        Language:    a.Language,
        RepoPrefix:  a.RepoPrefix,
        WorkspaceID: a.WorkspaceID,
        ProjectID:   a.ProjectID,
        Meta:        a.Meta,
    }
}

// AuditEdgeToBase 反向转换。Confidence 不回填（审计视角不可见）。
func AuditEdgeToBase(a AuditEdge) *basetypes.Edge {
    return &basetypes.Edge{
        From:            a.From,
        To:              a.To,
        Kind:            a.Kind,
        FilePath:        a.FilePath,
        Line:            a.Line,
        Origin:          a.Origin,
        Tier:            a.Tier,
        ConfidenceLabel: a.ConfidenceLabel,
        CrossRepo:       a.CrossRepo,
        Context:         a.Context,
        ReturnUsage:     a.ReturnUsage,
        Via:             a.Via,
        Alias:           a.Alias,
        Meta:            a.Meta,
    }
}
```

---

## 5. 接口函数设计（interfaces.go）

核心 `Auditor` + 5 个按审计场景分组的可选能力接口。**方法流（CallFlowAuditor）为首要接口**，数据流（DataFlowAuditor）为增强且明确基于名称关联+准确度标记。

### 5.1 核心接口

```go
package audit

import "internal/parser/basetypes"

// Auditor 漏洞查找工具的核心契约。
type Auditor interface {
    // ResolveNode 按名称或 ID 解析为 AuditNode。
    // 解析顺序：精确名 → 子串包含 → 节点 ID 直查。找不到返回错误。
    ResolveNode(nameOrID string) (AuditNode, error)

    // ResolveNodes 模糊解析多个候选（用于 Seed/Target 自动补全）。
    ResolveNodes(query string, limit int) ([]AuditNode, error)
}
```

### 5.2 方法流审计接口（CallFlowAuditor）—— P0 核心

```go
// CallFlowAuditor 方法流审计：调用方/被调用方/调用链。
// 基于 EdgeCalls 名称关联，不依赖类型推导，覆盖最全。
// 对应 basetypes.EdgeKind: EdgeCalls / EdgeInstantiates / EdgeCrossRepoCalls
type CallFlowAuditor interface {
    // FindCallers 查找谁调用了 symbol（反向调用链，EdgeCalls 反向 BFS）。
    // 典型场景：危险函数被谁调用。
    // 返回的边携带 Tier/Origin，调用方可按 MinTier 过滤名称推断结果。
    FindCallers(symbol string, opts FindOptions) ([]AuditNode, error)

    // FindCallees 查找 symbol 调用了谁（正向调用链，EdgeCalls 正向 BFS）。
    // 典型场景：入口方法的调用面。
    FindCallees(symbol string, opts FindOptions) ([]AuditNode, error)

    // FindCallChain 查找 from 到 to 的调用路径（EdgeCalls BFS 命中即止）。
    // 典型场景：handler 可达危险函数。
    FindCallChain(from, to string, opts FindOptions) ([]AuditPath, error)

    // FindCallersByDepth 反向 N 层调用方（不限定终点，展开调用方树）。
    FindCallersByDepth(symbol string, depth int, opts FindOptions) ([]AuditNode, error)
}
```

### 5.3 数据流审计接口（DataFlowAuditor）—— P1 增强

> **设计要点**：基于方法流（EdgeCalls）增强，数据流边（EdgeValueFlow/EdgeArgOf/EdgeReturnsTo）在方法流之上补充。类型不全时用名称生成边，Tier 标记 heuristic，**不因类型缺失漏边**。污染流（FindTaintPath）是本接口的一个方法，是数据流的使用方式。

```go
// DataFlowAuditor 数据流审计：参数流、返回值流、读写、污染链。
// 基于 EdgeValueFlow/EdgeArgOf/EdgeReturnsTo/EdgeReads/EdgeWrites + EdgeCalls。
// 准确度策略：名称关联优先，Tier 标记 heuristic 的边也返回，调用方按 MinTier 过滤。
type DataFlowAuditor interface {
    // FindTaintPath 污染传播路径：source→sink（污染流，数据流的使用方式）。
    // 沿 {EdgeValueFlow, EdgeArgOf, EdgeReturnsTo, EdgeCalls} 正向 BFS。
    // 跨函数经 EdgeArgOf（实参入）+ EdgeReturnsTo（返回出）桥接。
    // 返回路径每跳带 Tier，heuristic 跳需人工复核。
    FindTaintPath(source, sink string, opts FindOptions) ([]AuditPath, error)

    // FindArgFlow 实参到形参的数据流（EdgeArgOf）。
    // 典型场景：追踪某实参如何流入被调用函数。
    FindArgFlow(callSite string, opts FindOptions) ([]AuditPath, error)

    // FindReturnFlow 被调用函数返回值的数据流（EdgeReturnsTo）。
    // 配合 AuditEdge.ReturnUsage 判断返回值是否被使用（discarded/returned/argument）。
    // 注意：返回值关联可能不全（类型解析限制），Tier=heuristic 的边为名称推断。
    FindReturnFlow(callSite string, opts FindOptions) ([]AuditPath, error)

    // FindReads 查找读取了 symbol 的函数（EdgeReads 反向）。
    FindReads(symbol string, opts FindOptions) ([]AuditNode, error)

    // FindWrites 查找写入了 symbol 的函数（EdgeWrites 反向）。
    FindWrites(symbol string, opts FindOptions) ([]AuditNode, error)

    // FindFullDataContext 函数的完整数据上下文（邻域 ValueFlow/ArgOf/ReturnsTo 汇总）。
    FindFullDataContext(funcName string, opts FindOptions) ([]AuditEdge, error)
}
```

### 5.4 类型层级审计接口（TypeHierarchyAuditor）

```go
// TypeHierarchyAuditor 类型层级审计：虚调用目标、实现面、继承链。
// 对应 basetypes.EdgeKind: EdgeImplements/EdgeExtends/EdgeOverrides/EdgeComposes
type TypeHierarchyAuditor interface {
    // FindImplementations 查找接口/抽象类型的所有实现（EdgeImplements）。
    FindImplementations(iface string, opts FindOptions) ([]AuditNode, error)

    // FindOverrides 查找方法的重写链（EdgeOverrides）。
    FindOverrides(method string, opts FindOptions) ([]AuditNode, error)

    // FindAncestors 父类型链（EdgeExtends + EdgeComposes 正向）。
    FindAncestors(typeName string, opts FindOptions) ([]AuditNode, error)

    // FindDescendants 子类型链（EdgeExtends 反向）。
    FindDescendants(typeName string, opts FindOptions) ([]AuditNode, error)

    // ResolveVirtualCallTargets 虚调用可能目标集。
    // 联合 EdgeCalls + EdgeImplements/EdgeOverrides 解析动态派发目标。
    ResolveVirtualCallTargets(callSite string, opts FindOptions) ([]AuditNode, error)
}
```

### 5.5 审计专用接口（AuditInspector）

```go
// AuditInspector 审计专用：死代码、热点、入口点、连通性。
type AuditInspector interface {
    FindDeadCode(opts FindOptions) ([]AuditNode, error)
    FindHotspots(limit int, opts FindOptions) ([]AuditNode, error)
    FindEntryPoints(opts FindOptions) ([]AuditNode, error)
    FindOrphanNodes(opts FindOptions) ([]AuditNode, error)
    FindUnresolvedTargets(opts FindOptions) ([]AuditNode, error)
    ConnectivityReport() (ConnectivityReport, error)
}

// ConnectivityReport 连通性健康报告
type ConnectivityReport struct {
    TotalNodes       int            `json:"total_nodes"`
    TotalEdges       int            `json:"total_edges"`
    OrphanNodes      int            `json:"orphan_nodes"`
    UnresolvedByKind map[string]int `json:"unresolved_by_kind"`
    EntryPoints      int            `json:"entry_points"`
    DeadCode         int            `json:"dead_code"`
}
```

### 5.6 规则驱动审计接口（RuleDrivenAuditor）

```go
// RuleDrivenAuditor 规则驱动审计：解释 CallFlowRule 并执行批量方法流查询。
// 规则是查询参数的容器，不是引擎——执行仍走方法流 BFS。
type RuleDrivenAuditor interface {
    MatchCallFlow(rule CallFlowRule) (*RuleResult, error)
    MatchCallFlows(rules []CallFlowRule) (*AuditReport, error)
}
```

### 5.7 危险函数库（internal/audit/dangerous/）—— 增强项

危险函数不是独立查询接口，而是**用户定义的查询目标集合**。本子包提供各语言常见危险函数预设清单，作为方法流/数据流查询的 Seed/Target。

```go
package dangerous

// Category 危险函数类别
type Category string

const (
    CategoryCommandInjection   Category = "command-injection"
    CategoryPathTraversal      Category = "path-traversal"
    CategorySSRF               Category = "ssrf"
    CategoryDeserialization    Category = "deserialization"
    CategorySQLInjection       Category = "sql-injection"
    CategoryXSS                Category = "xss"
    CategoryCodeExecution      Category = "code-execution"
    CategoryCryptoMisuse       Category = "crypto-misuse"
    CategorySensitiveDataRead  Category = "sensitive-data-read"
    CategoryFileRead           Category = "file-read"
    CategoryFileWrite          Category = "file-write"
    CategoryNetworkBind        Category = "network-bind"
    CategoryProcessSpawn       Category = "process-spawn"
    CategoryRedirect           Category = "open-redirect"
)

// DangerousFunc 单个危险函数条目
type DangerousFunc struct {
    QualName    string   `json:"qual_name"`    // 限定名，作为查询 Seed/Target
    Name        string   `json:"name"`
    Category    Category `json:"category"`
    Language    string   `json:"language"`
    Package     string   `json:"package"`
    Description string   `json:"description"`
    TaintRole   string   `json:"taint_role"`   // sink/source/sink-source
}

// List 返回指定语言、指定类别的危险函数清单。category 为空则返回全部类别。
func List(language string, category Category) []DangerousFunc

// ListAll 返回指定语言的全部危险函数清单。
func ListAll(language string) []DangerousFunc

// Categories 返回所有类别枚举。
func Categories() []Category

// Languages 返回所有支持的语言。
func Languages() []string

// ToCallFlowRules 把危险函数清单批量转为方法流审计规则。
// direction: "backward"=查谁调用了危险函数；"forward"=查危险函数调用了谁。
func ToCallFlowRules(funcs []DangerousFunc, direction string, maxDepth int) []audit.CallFlowRule
```

**使用示例**：

```go
// 场景一：方法流——查谁调用了命令注入类危险函数（被调审计）
funcs := dangerous.List("go", dangerous.CategoryCommandInjection)
rules := dangerous.ToCallFlowRules(funcs, "backward", 8)
report, _ := adapter.MatchCallFlows(rules)

// 场景二：数据流/污染流——用户定义 source，内置危险函数作 sink
sinks := dangerous.List("go", dangerous.CategoryCommandInjection)
for _, sink := range sinks {
    paths, _ := dataFlowAuditor.FindTaintPath("handleRequest", sink.QualName, opts)
    // paths 每跳带 Tier，heuristic 跳需人工复核
}
```

---

## 6. 准确度标记机制

### 6.1 准确度来源

准确度信息源自 basetypes.Edge 的三个字段（已在 AuditEdge 透传）：
- `Origin`：`ast_resolved`（AST 精准解析）/ `lsp_resolved`（LSP 解析）/ `ast_inferred`（名称推断）
- `Tier`：由 Origin 归纳，`ast`/`lsp`（高置信）/ `heuristic`（名称推断，低置信）
- `ConfidenceLabel`：文本标签，对外展示

### 6.2 查询时准确度过滤

`FindOptions.MinTier` 控制返回边的最低准确度：
- `MinTier=""`（默认）：返回全部边，含 heuristic 名称推断边——**宁可多报**策略
- `MinTier="ast"`：只返回 AST/LSP 精准解析边——高置信审计
- `MinTier="lsp"`：只返回 LSP 解析边——最高置信

### 6.3 报告准确度透传

- `AuditPath.Edges` 每跳边携带 Tier/Origin/ConfidenceLabel。
- `AuditFinding.MinTier` 标注路径最低准确度，heuristic 路径需人工复核。
- 审计人员在 Web 界面按准确度着色：ast/lsp 绿色、heuristic 黄色。

### 6.4 降级策略

当后端类型解析不全时：
- 方法流（EdgeCalls）仍基于名称生成，Tier 标记 ast_resolved 或 ast_inferred。
- 数据流边（EdgeArgOf/EdgeReturnsTo）用名称关联生成，Tier 标记 heuristic。
- 不因类型缺失而漏边——审计场景宁可多报不可漏报。

---

## 7. EdgeKind 能力映射表

| EdgeKind | 审计接口方法 | 用途 | 准确度 |
|---|---|---|---|
| EdgeCalls | CallFlowAuditor 全方法, RuleDrivenAuditor | 方法流核心 | ast_resolved/ast_inferred |
| EdgeInstantiates | CallFlowAuditor（实例化视为调用） | 对象创建 | 同上 |
| EdgeCrossRepoCalls | CallFlowAuditor（跨仓库调用） | 跨仓库审计 | 同上 |
| EdgeValueFlow | DataFlowAuditor.FindTaintPath/FindFullDataContext | 函数内数据流 | ast（CPG-lite） |
| EdgeArgOf | DataFlowAuditor.FindTaintPath/FindArgFlow | 实参→形参 | 名称关联，可能 heuristic |
| EdgeReturnsTo | DataFlowAuditor.FindTaintPath/FindReturnFlow | 返回值→接收变量 | 名称关联，可能 heuristic，ReturnUsage 标注使用 |
| EdgeReads/EdgeWrites | DataFlowAuditor.FindReads/FindWrites | 读写分析 | ast |
| EdgeImplements | TypeHierarchyAuditor.FindImplementations/ResolveVirtualCallTargets | 接口实现 | ast/lsp |
| EdgeExtends/EdgeComposes | TypeHierarchyAuditor.FindAncestors/FindDescendants | 继承链 | ast/lsp |
| EdgeOverrides | TypeHierarchyAuditor.FindOverrides/ResolveVirtualCallTargets | 方法重写 | ast/lsp |
| EdgeCrossRepoImplements/Extends | TypeHierarchyAuditor | 跨仓库类型 | ast/lsp |
| EdgeTests/EdgeCoveredBy | AuditInspector（测试覆盖辅助） | 无测试覆盖符号 | ast |
| EdgeSimilarTo | AuditInspector（克隆检测辅助） | 重复代码 | heuristic |
| EdgeHandlesRoute | CallFlowAuditor（路由入口） | 路由可达性 | ast |
| EdgeProducesTopic/EdgeConsumesTopic | CallFlowAuditor（消息链路） | 消息流审计 | ast |
| EdgeExecutesProcess/EdgeReadsEnv/EdgeEmits/EdgeQueries/EdgeSpawns | 图能力边（备注） | 后端可选标注，危险函数判定以用户定义/dangerous 库为准 | ast（合成边） |

**未覆盖的 EdgeKind**（EdgeImports/EdgeDefines/EdgeContains 等结构性边）：图结构组织，不直接暴露为审计接口，adapter 实现时可作遍历辅助。

---

## 8. 能力清单总览

| 接口 | 优先级 | 方法数 | 对应 basetypes.EdgeKind | 审计场景 |
|---|---|---|---|---|
| Auditor（核心） | P0 | 2 | — | 节点解析 |
| **CallFlowAuditor** | **P0 核心** | 4 | EdgeCalls/EdgeInstantiates/EdgeCrossRepoCalls | **方法流：调用链回溯、危险函数被调** |
| DataFlowAuditor | P1 增强 | 6 | EdgeValueFlow/EdgeArgOf/EdgeReturnsTo/EdgeReads/EdgeWrites | **数据流+污染流（FindTaintPath）** |
| TypeHierarchyAuditor | P1 | 5 | EdgeImplements/EdgeExtends/EdgeOverrides/EdgeComposes | 虚调用目标、逃逸面 |
| AuditInspector | P2 | 6 | —（图结构层） | 死代码、热点、入口点 |
| RuleDrivenAuditor | P1 | 2 | EdgeCalls（经 CallFlowRule） | 批量规则审计 |
| dangerous 子包（增强） | — | 5 函数 | — | 内置危险函数库 |

**合计**：1 核心接口 + 5 可选接口，25 个方法 + 危险函数库增强。

**三大需求承载**：
- 方法流（P0 核心）→ CallFlowAuditor
- 数据流（P1 增强）→ DataFlowAuditor（除 FindTaintPath 外的方法）
- 污染流（数据流使用方式）→ DataFlowAuditor.FindTaintPath

---

## 9. 与 new-query-impl.md §15 的差异

| 维度 | §15 旧设计 | 本设计 |
|---|---|---|
| 节点类型 | `NodeRef`（4 字段） | `AuditNode`（12 字段，对齐 basetypes.Node） |
| 边类型 | 无（只有 Path.Kinds 字符串） | `AuditEdge`（14 字段，含准确度字段 Tier/Origin/ConfidenceLabel） |
| 路径类型 | `Path{Nodes, Kinds}` | `AuditPath{Nodes, Edges}`——边为一等公民，携带准确度 |
| 接口分组 | 9 个分散接口 | 5 个按场景分组（方法流核心/数据流增强/类型层级/审计/规则） |
| 优先级 | 平铺 | 方法流 P0 核心，数据流 P1 增强，污染流是数据流使用方式 |
| 准确度 | 无 | Tier/Origin/ConfidenceLabel 透传 + FindOptions.MinTier 过滤 |
| 转换函数 | 无 | convert.go 6 个互转函数 |

**演进理由**：
1. **方法流优先**：调用方/被调用方是审计最高频查询，基于 EdgeCalls 名称关联最易实现最全覆盖，定为核心。
2. **准确度优先于精准**：返回值类型可能解析不全，强求精准会漏边。用名称关联 + Tier 标记，宁可多报不可漏报。
3. **边作为一等公民**：污点分析需读 Edge.Context/ReturnUsage 判断数据是否真流到 sink，且需 Tier 判断准确度。
4. **污染流不单列**：污染流是数据流的使用方式（source→sink 的 BFS），作为 DataFlowAuditor 的一个方法，无需独立接口。
5. **危险函数去接口化**：危险函数由用户定义，作 Seed/Target 喂给方法流/数据流，dangerous 子包提供预设清单增强。

---

## 10. query 适配层实现映射

`query/auditAdapter.go` 实现各接口，调用底层 Engine 能力，经转换函数产出 audit 类型，准确度字段透传：

| audit 接口方法 | adapter 实现 | 底层 Engine 调用 | 转换 |
|---|---|---|---|
| Auditor.ResolveNode | 解析 + `NodeToAudit` | FindNodesByName/Containing + GetNode | Node→AuditNode |
| CallFlowAuditor.FindCallers | `NodesToAudit` | `Callers(symbol)` | []*Node→[]AuditNode |
| CallFlowAuditor.FindCallChain | 路径组装 + `NodesToAudit`+`EdgesToAudit` | `MatchCallFlow({from,forward,to})` | SubGraph→AuditPath（边带 Tier） |
| DataFlowAuditor.FindTaintPath | 路径组装 | `TaintPath(source,sink)` | SubGraph→[]AuditPath（每跳带 Tier） |
| DataFlowAuditor.FindArgFlow | 路径组装 | 沿 EdgeArgOf BFS | SubGraph→[]AuditPath |
| DataFlowAuditor.FindReturnFlow | 路径组装 | 沿 EdgeReturnsTo BFS | SubGraph→[]AuditPath（带 ReturnUsage） |
| DataFlowAuditor.FindReads | `NodesToAudit` | `ReadsOf(symbol)` | []*Node→[]AuditNode |
| TypeHierarchyAuditor.FindImplementations | `NodesToAudit` | `Implementations(iface)` | []*Node→[]AuditNode |
| TypeHierarchyAuditor.ResolveVirtualCallTargets | `NodesToAudit` | `VirtualCallTargets(call)` | []*Node→[]AuditNode |
| AuditInspector.FindDeadCode | `NodesToAudit` | `DeadCode()` | []*Node→[]AuditNode |
| RuleDrivenAuditor.MatchCallFlows | 循环 MatchCallFlow | `MatchCallFlows` | AuditReport |

**能力探测**：adapter 启动时类型断言各可选接口，全部 true 即声明全能力；后端缺少可选接口时对应方法走降级实现或返回 ErrUnsupported。

---

## 11. 落地顺序

| 步骤 | 内容 | 验收 |
|---|---|---|
| 1 | `internal/audit/types.go`：全部结构体 + Severity/Category/Tier 枚举 | 编译通过 |
| 2 | `internal/audit/convert.go`：6 个互转函数（含准确度字段透传） | 单元测试覆盖字段保留 |
| 3 | `internal/audit/interfaces.go`：Auditor + 5 可选接口 + ConnectivityReport | 编译通过、零下游依赖 |
| 4 | `internal/audit/dangerous/` 子包：Category + DangerousFunc + List/ToCallFlowRules + 各语言清单 | 零 graph_store/query 依赖 |
| 5 | 验证依赖：`go list -deps ./internal/audit/` 仅含 basetypes（来自 convert.go） | 零 graph_store/query 依赖 |
| 6 | `query/auditAdapter.go`：实现各接口，调用 Engine + 转换函数 | 能力探测测试全 true |

**依赖顺序**：audit 包（步骤 1-3）+ dangerous 子包（步骤 4）可独立先行；query 适配层（步骤 6）依赖 query.Engine 就绪。

**实现优先级**：方法流（CallFlowAuditor）先落地（P0），数据流（DataFlowAuditor）次之（P1），dangerous 子包可与方法流并行。
