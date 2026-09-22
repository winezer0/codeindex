# TextSearchEngine 统一文本搜索实施方案

## 实施状态（2026-09-17）

- 已完成：新增 `codeindex/textsearch`，迁移 `grep_code`、REG、PII、COMP 与冻结扫描计划。
- 已完成：Engine 将文件规则批量编译为稳定 Pattern ID，一次遍历/读取后按规则分发；图规则保持独立执行。
- 已完成：删除 RegexScan 私有文件遍历、读取、Worker Pool 与正则匹配实现；Finding 映射和 COMP 图谱补全仍由 RegexScan 持有。
- 已验证：共享引擎、`grep_code`、RegexScan、Engine 定向测试及工作区编译回归。
- 已完成：文本搜索预算接入 Engine 统一配置；COMP 按已解析 Sink 去重图链查询；新增多 Pattern 基准与批量隔离测试。
- 已完成：`ExecuteTo` 通过有序 Collector 流式发送到 Sink，Sink 错误会取消剩余工作并原样传播。
- 已完成：修复 `grep_code` 路径兼容语义、冻结空清单校验、路由后严格字节预算、精确 Pattern 截断、超长行处理和 `RunRuleModes` 批量化。
- 已完成：冻结执行报告持久化文件数、字节数、Pattern 检查数、跳过/失败数和截断原因；耗时仅保留为运行指标，避免污染确定性报告。
- 已完成：普通 Rule Scan 通过 `RunWithDiagnostics` 将同一组确定性指标写入最终 `AuditReport.Metadata`。
- 已完成：以显式 `sizeKnown` 封闭零字节文件增长的总字节预算竞态；诊断增加按 Pattern 的实际扫描文件数，规则报告据此计数；单规则多个截断表达式全部保留在 `IncompleteIssue.Patterns`，不保留单值兼容字段。

## 一、目标

新增共享 `TextSearchEngine`，作为与规则模式无关的底层文本搜索引擎，统一提供安全文件枚举、受限读取、多模式正则匹配、并发调度和完整性诊断。

调用关系固定为：

```text
REG ──────┐
PII ──────┼──> TextSearchEngine ──> TextMatch + Diagnostics
COMP ─────┤
grep_code ┘
```

`TextSearchEngine` 不理解 `Finding`、规则类别、图谱或审计报告。REG、PII、COMP 和 `grep_code` 分别负责把原始匹配转换为自己的领域输出。

## 二、现状与问题

### 2.1 ScanEngine RegexScan

当前 `mgsast/scanengine/regexscan` 自行实现：

- 项目目录遍历；
- 语言扩展名过滤；
- 文件大小约束；
- 文件 Worker Pool；
- 正则匹配和行列计算；
- `Finding` 构造；
- COMP 图谱补全。

主要问题：

1. 文件搜索、规则语义和图谱补全耦合在同一包中。
2. 不同文件规则按规则分别执行，可能重复遍历和读取同一文件。
3. 文件跳过策略、二进制检测和诊断语义与 `grep_code` 不一致。
4. 规则 Worker 与文件 Worker 嵌套，容易产生并发过量。

### 2.2 CodeIndex GrepCode

当前 `codeindex/tools/grepcode` 自行实现：

- 根目录与请求路径约束；
- 目录遍历；
- 忽略目录和符号链接；
- 二进制文件检测；
- 单正则逐行匹配；
- 文件数、文件大小和结果数限制。

主要问题：

1. 文件匹配串行执行，大型仓库性能受限。
2. 与 RegexScan 重复实现文件遍历、安全校验、读取和正则执行。
3. 只能表达单次工具请求，不能直接承载多规则批量扫描。

## 三、架构边界

### 3.1 包归属

共享实现放入 CodeIndex 根级的独立文本搜索能力包：

```text
codeindex/textsearch/
├── types.go
├── plan.go
├── walker.go
├── executor.go
├── line_matcher.go
├── whole_file_matcher.go
├── collector.go
├── diagnostics.go
└── options.go
```

包文件数控制在 9 个以内。依赖方向为：

```text
codeindex/tools/grepcode   ──> codeindex/textsearch
mgsast/scanengine/regexscan ──> codeindex/textsearch
```

`textsearch` 禁止依赖 MCP、`toolscontract`、ScanEngine、AuditFlow、Finding 或具体规则类型。

选择放在 CodeIndex 的原因：

- `grep_code` 已属于 CodeIndex 的仓库搜索能力；
- mgsast 已单向依赖 CodeIndex；
- 避免 CodeIndex 反向依赖 mgsast；
- 根级包直接表达稳定、可复用的文本搜索能力，避免将基础能力归入工具适配层或语义模糊的 `pkg` 目录；
- 文件搜索不是语言解析能力，不应放入 parser。

### 3.2 职责划分

`TextSearchEngine` 负责：

- 编译并验证文本模式；
- 安全解析扫描根目录和请求子路径；
- 枚举候选文件；
- 应用目录、路径、Glob、扩展名和测试文件策略；
- 有界并发读取；
- 行级或整文件正则匹配；
- 生成稳定排序的 `TextMatch`；
- 记录跳过、失败、取消和预算截断诊断。

`TextSearchEngine` 不负责：

- 判断 REG、PII 或 COMP；
- 构造 ScanEngine `Finding`；
- 查询 CodeIndex 图谱；
- COMP 调用链补全；
- 漏洞分级、置信度和报告生成。

## 四、核心模型

```go
// Engine executes immutable bounded text-search plans.
type Engine struct {
	options Options
}

// Plan describes one frozen text-search execution.
type Plan struct {
	Root     string
	Path     string
	Patterns []Pattern
	Files    []SourceFile
	Policy   FilePolicy
	Budget   Budget
	Mode     MatchMode
	Emission EmissionMode
	Errors   ErrorPolicy
}

// SourceFile is a frozen, root-relative scan input. When Files is non-empty,
// Engine must not rediscover files from the active filesystem.
type SourceFile struct {
	Path            string
	Size            int64
	ModifiedUnixNano int64
	Digest          string
	Language        string
	IsTest          bool
}

type Pattern struct {
	ID              string
	Expression      string
	CaseInsensitive bool
	Extensions      []string
	AllowedPaths    []string
}

type MatchMode string

const (
	MatchLine      MatchMode = "line"
	MatchWholeFile MatchMode = "whole_file"
)

type EmissionMode string

const (
	EmitPerLine       EmissionMode = "per_line"
	EmitPerOccurrence EmissionMode = "per_occurrence"
)

type FilePolicy struct {
	Glob              string
	ExcludedDirs      []string
	SkipSymlinks      bool
	SkipBinary        bool
	NormalizeNewlines bool
}

type ErrorPolicy string

const (
	ErrorStrict  ErrorPolicy = "strict"
	ErrorPartial ErrorPolicy = "partial"
)

type Budget struct {
	MaxFiles            int
	MaxFileBytes        int64
	MaxTotalBytes       int64
	MaxMatches          int
	MaxMatchesPerFile   int
	MaxMatchesPerPattern int
	MaxPatternChecks    int64
	Workers             int
	QueueSize           int
}

type Match struct {
	PatternID  string
	FilePath   string
	StartByte  int
	EndByte    int
	StartLine  int
	EndLine    int
	StartColumn int
	EndColumn   int
	MatchedText string
	LineText    string
	ContextText string
}

type Issue struct {
	Code       string
	FilePath   string
	PatternIDs []string
	Reason     string
}

type Result struct {
	Matches     []Match
	Diagnostics Diagnostics
}

// MatchSink consumes matches without forcing Engine to retain every match.
type MatchSink interface {
	Accept(context.Context, Match) error
}
```

公开函数保持最小化。`Execute` 是收集型便捷入口，`ExecuteTo` 是大型扫描的主入口：

```go
func New(options Options) (*Engine, error)
func (e *Engine) Execute(ctx context.Context, plan Plan) (Result, error)
func (e *Engine) ExecuteTo(ctx context.Context, plan Plan, sink MatchSink) (Diagnostics, error)
```

`Execute` 内部使用有界收集 Sink，并受 `MaxMatches` 约束；ScanEngine 批量扫描优先使用 `ExecuteTo`，边消费边映射为规则结果，避免所有匹配长期驻留内存。

所有 Pattern ID 在一个 Plan 内必须唯一，并由调用方使用稳定的“规则身份 + Pattern 身份”生成。`TextSearchEngine` 在执行前拒绝重复 ID，避免批量结果和诊断归属错误。

## 五、执行模型

### 5.1 冻结计划

执行前完成：

1. 校验 Root、Path、模式和预算。
2. 编译所有正则，运行期间不再编译。
3. 规范化扩展名、AllowedPaths 和忽略目录。
4. 使用 `regexp.LiteralPrefix` 提取安全的固定前缀；没有可靠前缀时不启用快速过滤。
5. 为每个 Pattern 保存稳定 ID，禁止使用切片下标作为外部身份。

ScanEngine Planner 必须在组装 Plan 前逐规则验证和编译 Pattern：

- 无效 Pattern 只记录到所属规则，其他规则继续规划；
- 仅有效 Pattern 进入共享 Plan；
- `TextSearchEngine` 仍执行防御性编译校验，若收到非法 Pattern，视为调用方构造了非法 Plan 并终止该 Plan；
- `grep_code` 的单 Pattern 非法时继续按现有协议直接返回错误。

这样既保留 ScanEngine 的单规则失败隔离，也不要求通用基础引擎理解 Rule 类型。

同时构建不可变 Pattern 路由索引：

```text
扩展名       -> Pattern IDs
AllowedPath  -> Pattern IDs
固定前缀     -> Pattern IDs
无固定前缀   -> Pattern IDs
```

文件 Worker 必须先按扩展名和路径筛选 Pattern，再执行安全固定前缀预检，禁止对每个文件无条件执行全部 Pattern。大小写不敏感 Pattern 只有在前缀预检能够保持完全等价时才允许启用该优化。

### 5.2 单次枚举与有界流水线

```text
Walker
  -> bounded jobs channel
  -> global file workers
  -> per-file multi-pattern matching
  -> ordered collector
  -> Result
```

约束：

- 一个 Plan 只遍历目录一次。
- 一个文件只读取一次，并执行该文件适用的全部 Pattern。
- Worker 数和队列长度均受预算限制。
- 达到任一预算后停止派发任务，并取消未开始工作。
- 不为每个文件或 Pattern 创建独立 goroutine。

文件来源分为两种且互斥：

1. `Plan.Files` 非空：使用调用方提供的冻结 SourceInventory，不执行目录发现。
2. `Plan.Files` 为空：由 Walker 从 Root/Path 发现文件，主要用于 `grep_code` 和非冻结工作区搜索。

真实审计必须优先传入冻结 SourceInventory。`TextSearchEngine` 只读取 `SourceFile.IsTest`，不自行硬编码各语言测试文件命名规则；测试文件识别由 SourceInventory 生产方负责。

测试文件范围由调用方在构建 Plan 前决定：

- SourceInventory 模式由调用方依据 `SourceFile.IsTest` 预先筛选 `Plan.Files`；
- 目录发现模式不提供跨语言 `IncludeTestFiles` 判断，调用方只能通过 Path、Glob、AllowedPaths 或预构建文件清单控制范围；
- `TextSearchEngine` 不持有 `IncludeTestFiles` 配置，避免与语言专用测试分类规则重复。

SourceInventory 只冻结文件清单，不等同于冻结源码内容。`ModifiedUnixNano` 用于变化检测，`Digest` 非空时用于强校验；需要强一致性的 AuditFlow 必须传入冻结源码副本对应的 Root 和清单。

`Digest` 采用 `sha256:<lowercase-hex>` 格式。引擎在读取文件的同一过程中计算摘要，禁止为了校验再次读取文件；格式非法视为非法 Plan。

### 5.3 两种匹配模式

`MatchLine`：

- 面向 `grep_code`；
- 使用有界行读取；
- 正则不跨行；
- 仅命中时复制行内容。
- `EmitPerLine` 对每个“文件 + 行 + Pattern”最多输出一条 Match，即使同一行多次命中，用于保持 `grep_code` 现有语义。
- 完整原始行写入 `LineText`，`grepcode` Adapter 必须从该字段生成现有 `Content`，不得使用截断上下文替代。

`MatchWholeFile`：

- 面向 REG、PII、COMP；
- 在 `MaxFileBytes` 内一次读取文件；
- 支持跨行正则；
- 首次命中后按需构建行偏移索引；
- 输出精确字节、行列和上下文。
- `EmitPerOccurrence` 为每个匹配位置输出一条 Match，用于保持 REG、PII、COMP 现有语义。

合法组合固定为：

```text
MatchLine      + EmitPerLine
MatchWholeFile + EmitPerOccurrence
```

其他组合在当前版本视为非法 Plan，避免产生未经定义的兼容行为。

两种模式只共享 Walker、Reader、预算、Worker Pool 和诊断框架；匹配器分别实现为 `LineMatcher` 与 `WholeFileMatcher`，禁止用大量模式分支维护一个复杂 Matcher。

换行语义由 `FilePolicy.NormalizeNewlines` 显式控制：

- `grep_code` 使用 `false`，保持现有逐行内容语义；
- REG、PII、COMP 使用 `true`，保持现有 CRLF 规范化后的行列计算；
- 该字段属于 Plan 分组键，禁止在同一 Plan 中混合两种语义。

### 5.4 确定性输出

并发执行结束后按以下键稳定排序：

```text
FilePath, StartByte, EndByte, PatternID
```

同一 Plan 在不同 Worker 数下必须产生完全相同的结果和诊断顺序。

`ExecuteTo` 同样必须按稳定顺序调用 Sink，而不是暴露 Worker 完成顺序。实现使用“文件序号 + 有界重排缓冲区”：

- Walker 按规范化路径顺序分配文件序号；
- Worker 返回带序号的文件结果；
- Collector 只按连续序号向 Sink 提交；
- 重排缓冲区达到 QueueSize 后对 Worker 施加背压；
- Sink 返回错误时立即取消派发并将该错误返回调用方。

单个慢文件可能暂时阻塞后续提交，但内存受 QueueSize、单文件匹配预算和总匹配预算共同限制。

## 六、调用方适配

### 6.1 REG

```text
REG Rule
  -> Pattern
  -> TextSearchEngine.MatchWholeFile
  -> TextMatch
  -> REG Finding Mapper
```

Mapper 保留现有规则名称、严重级别、类别、标签、命中文本和上下文映射行为。

### 6.2 PII

PII 与 REG 共用执行路径，但由独立 Mapper 保留 PII 类别和证据语义。底层引擎不通过 Mode 判断结果类型。

### 6.3 COMP

```text
COMP Rule
  -> TextSearchEngine
  -> TextMatch
  -> 定位图谱 Sink
  -> QueryChains
  -> COMP Finding
```

文件搜索和图谱补全必须分离：

- `TextSearchEngine` 只返回文本命中；
- COMP Adapter 将命中解析为 Sink；
- Graph Enricher 查询入口到 Sink 的调用路径；
- 图谱不可用或找不到路径时，按现有 COMP 语义处理，不污染文本搜索诊断。

COMP 行为必须通过契约测试固化：

| 场景 | 结果 |
|---|---|
| 文本未命中 | 不生成 Finding |
| 文本命中但无法解析图谱 Sink | 不生成 COMP Finding，记录图谱定位诊断 |
| Sink 已解析但不存在 Source→Sink 路径 | 不生成 COMP Finding，保留 `no_path` 诊断 |
| 图查询发生可恢复 Gap 或截断 | 返回已有路径 Finding，并附加 Gap/Truncation 证据 |
| 图查询执行失败 | 返回该 COMP 规则错误，不把纯文本命中降级成 REG Finding |
| 同一文本命中对应多条路径 | 先按现有路径保留策略选择，再以稳定身份生成 Finding |

迁移前使用现有 COMP 测试锁定上述行为；若现有实现与表格不一致，应先记录实际契约并由实现方案显式决定，禁止在基础设施重构中静默改变业务语义。

COMP 图谱补全不得按每个文本 Match 无界执行独立查询。Graph Enricher 应：

1. 先将文本位置解析为 Sink 节点。
2. 按规则、Source 集合、Sink ID、深度和图查询策略构造稳定查询键。
3. 对相同查询键只执行一次 `QueryChains`，复用 Path、Gap 和 Truncation 结果。
4. 使用独立的有界图查询 Worker Pool，不占用文本文件 Worker。
5. 将复用的图查询结果映射回每个独立文本位置，保持 Finding 身份和位置独立。

### 6.4 grep_code

`grepcode.Searcher` 保留现有公开 API，内部转换为 `textsearch.Plan`：

```text
grepcode.Request
  -> MatchLine Plan
  -> TextSearchEngine.Execute
  -> grepcode.Result
```

兼容规则：

- 默认上限保持 4 MiB、10000 文件、200 结果；
- 保持 `.git`、`node_modules`、`vendor`、`.codegraph` 默认跳过；
- 保持 Path、Glob、AllowedPaths 和大小写选项；
- `Diagnostics.Truncated` 映射到 `grepcode.Result.Truncated`；
- 不改变现有 JSON 协议。

`grep_code` 使用 `ErrorStrict`，保持现有一般遍历错误直接失败的行为；只有现有协议已经视为上限的文件数和结果数映射为 `Truncated`。REG、PII、COMP 使用 `ErrorPartial`，可保留已获得匹配并将文件级失败投影为 `IncompleteScanError`。

## 七、ScanEngine 批量规则规划

仅替换 `scanFiles` 仍会让不同规则重复读取项目。ScanEngine 必须新增文件规则批量规划：

1. 将全部 REG、PII、COMP 规则收集为文件规则集合。
2. 按兼容的文件策略分组。分组键固定为：扫描根、冻结 SourceInventory 身份、读取模式、输出粒度、换行规范化策略、目录策略、符号链接策略、二进制策略和单文件大小预算。测试文件已由 SourceInventory 生产方预先筛选，不再作为引擎内分组策略。
3. 每组构建一个包含多 Pattern 的 Plan。
4. 每组只枚举和读取一次。
5. 按 Pattern ID 将 Match 分派回对应规则 Mapper。
6. COMP Finding 再进入图谱补全阶段。

CF、TF 继续由图路径执行器处理，不进入 `TextSearchEngine`。

Engine 顶层并发调整为两个受控阶段：

```text
Graph rules: CF / TF
File plans: REG / PII / COMP
```

禁止继续使用“规则 Worker × 文件 Worker”的嵌套并发模型。

## 八、完整性与安全策略

### 8.1 路径安全

- Root 必须解析为现有目录。
- Path 必须位于 Root 内。
- 默认不跟随符号链接。
- 打开文件前再次验证最终路径仍位于 Root 内。
- 打开后复核文件身份、大小和修改时间；发现替换或变化时按错误策略失败或记录诊断。
- 所有输出路径统一为相对 Root 的 `/` 路径。

路径解析和打开之间仍存在平台相关 TOCTOU 窗口。本引擎面向本地可信源码工作区，只提供尽力防护，不宣称能够抵抗具有并发修改文件系统权限的恶意进程；该安全边界必须写入包文档。

### 8.2 文件变化

枚举时记录大小和纳秒修改时间；存在 Digest 时同时校验内容摘要。读取完成后发现变化时记录：

```text
file_changed_during_scan
```

真实 AuditFlow 应优先使用冻结的 SourceInventory 生成 Plan。普通 `grep_code` 允许扫描活动工作区，但必须响应 Context 取消。

### 8.3 跳过策略

忽略目录不能由底层引擎全局硬编码：

- `grep_code` Adapter 提供工具搜索默认忽略目录；
- ScanEngine 从审计配置生成安全扫描策略；
- 供应链或依赖扫描可以显式包含依赖目录；
- 所有跳过行为写入 Diagnostics。

## 九、诊断与错误模型

底层错误分为：

1. 执行失败：非法正则、Root 无效、路径越界，直接返回 error。
2. 可恢复不完整：文件过大、读取失败、文件变化，保留结果并记录 Issue。
3. 预算截断：达到文件、字节、匹配或检查预算，设置 Truncated。
4. Context 取消：返回已有内部结果和 `context` 错误；由上层决定是否暴露部分结果。

`ErrorStrict` 与 `ErrorPartial` 只控制文件级可恢复错误；非法 Plan、非法正则、路径越界、Sink 返回错误和 Context 取消始终作为执行错误返回。

```go
type Diagnostics struct {
	Truncated      bool
	Reasons        []string
	ScannedFiles   int
	ScannedBytes   int64
	SkippedFiles   int
	FailedFiles    int
	PatternChecks  int64
	Issues         []Issue
}
```

Issue 必须关联受影响的 Pattern ID：

- Pattern 专用错误只关联对应 Pattern；
- 文件读取失败关联该文件适用的全部 Pattern；
- 全局预算截断通过 Reasons 表达，不复制到每个 Pattern；
- Adapter 根据 Pattern ID 将 Issue 投影回所属规则。

RegexScan Adapter 将可恢复不完整转换为现有 `IncompleteScanError`；`grep_code` 只投影当前协议支持的 `Truncated`。

## 十、性能策略

1. 使用共享、不可变的已编译正则。
2. 每个文件一次读取、匹配所有适用 Pattern。
3. 通过扩展名和安全固定前缀尽早过滤。
4. 延迟构建行偏移索引和上下文字符串。
5. 使用全局有界 Worker Pool，禁止嵌套 Worker。
6. 限制打开文件数、队列长度、总读取字节和 Pattern 检查次数。
7. 不使用不安全正则引擎；继续采用 Go RE2 语义。
8. 不为性能将多个正则盲目拼成一个大 Alternation，以免改变捕获、错误归属和模式身份。

默认 Worker 数必须通过基准确定，不能仅按 `GOMAXPROCS` 固定推导。配置未指定时采用保守默认值，并允许调用方覆盖。

配置所有权固定为：

- `textsearch` 提供单一保守默认预算和 `Normalize`/`Validate`；
- CodeIndex `grepcode` Adapter 只覆盖工具协议明确规定的限制；
- mgsast 根级 `config` 聚合产品级文本扫描配置，并由组合根注入 ScanEngine；
- REG、PII、COMP 及具体规则不得各自定义冲突的 Worker、文件大小或全局预算默认值；
- 规则只允许声明与规则语义直接相关的 Pattern、语言和路径约束。

## 十一、迁移步骤

### 阶段一：建立共享内核

1. 新增 `codeindex/textsearch`。
2. 迁移并统一路径安全、文件预算和诊断模型。
3. 实现 Pattern 路由索引、`LineMatcher`、`WholeFileMatcher` 和 `MatchSink`。
4. 实现有界有序 Collector 和 Sink 错误传播。
5. 为行级、整文件、多 Pattern、冻结 SourceInventory、取消和确定性排序建立单元测试。

### 阶段二：迁移 grep_code

1. 保留 `grepcode.Request/Result/Searcher`。
2. 内部适配 `TextSearchEngine`。
3. 验证现有测试输出完全一致。
4. 增加串行旧实现与并行新实现的性能基准。

### 阶段三：迁移 RegexScan

1. 将文件枚举、读取和匹配迁移到 `TextSearchEngine`。
2. 保留现有 Finding 映射和 COMP 图谱补全。
3. 删除 `regexscan` 内重复的 `collectFiles`、`scanFiles`、读取和路径实现。
4. 验证 REG、PII、COMP 结果完全一致。

### 阶段四：文件规则批量化

1. 修改 Engine 调度，预先分离图规则与文件规则。
2. 对文件规则构建分组 Plan。
3. 一次扫描后按 Pattern ID 分发结果。
4. 移除嵌套文件 Worker。
5. 通过组合根注入统一预算与并发配置。
6. 为 COMP Graph Enricher 增加查询键去重和独立有界 Worker Pool。

### 阶段五：配置与观测

1. 将并发和预算接入统一配置。
2. 增加扫描文件数、字节数、Pattern 检查数、跳过数和耗时指标。
3. 在审计报告元数据中记录扫描范围和截断原因。
4. 按根项目与子模块要求同步更新相关 `implementation-notes.md`，记录包边界、默认预算和兼容语义决策。

## 十二、测试与基准

### 12.1 单元测试

- 空查询和非法正则；
- 单行、多行和 Unicode 行列定位；
- CRLF 与 LF 一致性；
- grep_code 原始 LineText 与 RegexScan 换行规范化兼容；
- 多 Pattern 同文件匹配；
- 扩展名、Glob、AllowedPaths 和测试文件过滤；
- 忽略目录、符号链接和路径逃逸；
- 二进制、空文件和超大文件；
- MaxFiles、MaxTotalBytes、MaxMatches 和 MaxPatternChecks；
- Context 取消；
- Strict/Partial 错误策略；
- 收集 Sink 与流式 Sink 的结果一致性；
- Sink 返回错误时停止派发并正确返回错误；
- EmitPerLine 同一行多次命中只输出一次，EmitPerOccurrence 保留所有位置；
- 扩展名、AllowedPath 和固定前缀 Pattern 路由；
- 冻结 SourceInventory 模式不执行目录发现；
- 重复 Pattern ID 和非法模式组合；
- 非法 Pattern 在 ScanEngine Planner 中按规则隔离；
- 不同 Worker 数下结果完全一致；
- 文件变化诊断；
- REG、PII、COMP 和 grep_code Adapter 映射。

### 12.2 回归测试

- `grep_code` 旧接口响应完全一致；
- ScanEngine 现有 REG、PII、COMP fixture 结果完全一致；
- COMP 图谱补全结果不受文本内核迁移影响；
- COMP 的无 Sink、无路径、Gap、截断、查询失败和多路径契约保持一致；
- 相同 COMP 图查询键只执行一次并正确映射回多个文本位置；
- 部分失败仍保留已获得 Finding；
- 产品级 IncludeTestFiles 策略能够改变传入 Plan 的预筛选 SourceInventory，并产生对应扫描结果。

### 12.3 性能基准

至少覆盖：

1. 100、10000、100000 个小文件。
2. 少量大文件。
3. 1、10、100、1000 个 Pattern。
4. 低命中率和高命中率。
5. Worker 数 1、2、4、8、16。
6. 单规则旧实现与批量新实现。

验收时比较：

- 总耗时；
- 首个结果耗时；
- 文件读取次数；
- 总读取字节；
- CPU 时间；
- 峰值内存；
- 打开文件峰值。

量化门槛：

- `grep_code` 在现有基准集上不得比旧实现慢超过 5%；
- 10 条及以上兼容文件规则时，文件打开和读取次数相对逐规则扫描至少下降 80%；
- 批量模式峰值内存不得超过旧实现的 1.25 倍，并受 Match/字节预算硬限制；
- 不同 Worker 数的结果与诊断必须完整相等；
- Context 取消后 500ms 内停止继续派发新文件任务；
- 达到任一硬预算后不得再增加对应计数，允许已在执行的 Worker 完成安全收敛；
- 未达到预期门槛时不得删除旧实现，必须先通过 profile 定位瓶颈并记录调整结果。

性能门槛使用固定方法测量：

- 使用版本固定且纳入仓库的 benchmark fixture；
- 每组先预热，再至少执行 5 次有效测量；
- 使用中位数比较耗时和内存，不使用单次结果；
- 新旧实现在相同机器、缓存状态、Worker 数和 Go 版本下运行；
- 报告必须记录命令、环境、样本值、中位数及 CPU/内存 profile 路径；
- CI 环境不稳定时，5% 耗时门槛作为人工复核门禁，文件读取次数、结果一致性和预算约束仍作为确定性自动门禁。

## 十三、验收标准

1. REG、PII、COMP、`grep_code` 均通过同一个 `TextSearchEngine` 执行文本搜索。
2. `TextSearchEngine` 不依赖任何业务模式或 Finding 类型。
3. 同一扫描分组内每个文件只枚举、读取一次。
4. ScanEngine 不再使用嵌套的规则 Worker 与文件 Worker。
5. `grep_code` 对外请求与响应协议保持不变。
6. 现有 REG、PII、COMP 和 grep_code 测试结果保持一致。
7. 路径安全、忽略范围、预算和不完整扫描均有结构化诊断。
8. 不同 Worker 数下结果顺序和内容完全一致。
9. 产品级 IncludeTestFiles 配置通过 SourceInventory 生产方实际控制文本扫描范围，`TextSearchEngine` 内不重复判断测试文件。
10. 大型多规则扫描的文件读取次数从“文件数 × 规则组数”降低为“文件数 × 兼容策略组数”。
11. Pattern 路由避免对明显不适用的文件执行正则，且不得改变召回结果。
12. 大型扫描可使用流式 MatchSink，不要求全部匹配驻留内存。
13. GrepCode 严格错误语义和 ScanEngine 部分结果语义均保持兼容。
14. COMP 边界场景均有显式契约测试。
15. grep_code 保持每个命中行一条结果，REG、PII、COMP 保持每个匹配位置一条结果。
16. SourceInventory 清单变化和可选 Digest 校验具有明确诊断。
17. COMP 相同图查询键不会重复访问图后端。
18. 性能达到第十二节量化门槛，并使用固定测量方法复核。
19. 新增和修改包测试覆盖率不低于 80%。
20. 相关代码文件不超过 400 行，包内手写非测试文件不超过 15 个。

## 十四、明确不做

- 不把 `TextSearchEngine` 暴露为新的 MCP 工具。
- 不让 COMP 通过 Agent 调用 `grep_code` 完成确定性扫描。
- 不改变 CF、TF 的图查询实现。
- 不在本次重构中引入数据库或缓存格式迁移。
- 不为旧的内部 `regexscan` 私有函数提供兼容层；调用方直接迁移到统一入口。
