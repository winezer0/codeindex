# Tools 一个核心服务两种入口设计方案

## 1. 背景与目标

当前代码索引能力分布在以下位置：

- `codeindex/tools/search_code`：混合代码搜索算法与执行。
- `codeindex/tools/grep_code`：原始文本正则搜索与文件安全限制。
- `codeindex/tools/query`：查询服务编排、结果转换，以及调用图、数据流、文件和影响分析能力。
- `codeindex/tools/contract`：直接调用和 MCP 共用的工具 DTO。
- `codeindex/mcp/toolapi`：MCP 工具注册、Schema、JSON 解码和指标；不承载查询领域实现。
- `mgsast/auditflow/tools`：Eino 工具适配、审计文件沙箱和工具装配。

本方案的目标是：

1. 所有工具能力只有一套核心实现。
2. 同一套能力既可以通过 MCP 调用，也可以通过 Go 包直接调用。
3. 核心工具不依赖 MCP、mgsast 或 Eino。
4. MCP 只负责协议适配，不复制业务逻辑。
5. 直接调用与 MCP 调用使用相同的请求、响应、错误和截断语义。

## 2. 总体架构

```text
直接 Go 调用 ───────────────────────┐
                                   │
MCP JSON/JSON-RPC → mcp/toolapi ──┼→ tools/query
                                   │       │
                                   │       ├→ tools/search_code
                                   │       ├→ tools/grep_code
                                   │       ├→ graph/graphquery
                                   │       └→ others/dataflow
                                   │
                                   └→ tools/contract
```

核心原则是“一个查询服务、两个入口”：

- 直接调用方直接使用 `tools/query` 或底层专用工具包。
- MCP 调用方由 `mcp/toolapi` 将 JSON 请求转换为同样的类型，再调用 `tools/query`。
- 两种入口不能各自实现搜索、图遍历或结果格式化逻辑。

## 3. 目标目录结构

```text
codeindex/
├── tools/
│   ├── contract/              # 所有工具共享的传输无关合同
│   ├── file/                  # 受限文件读取、列表和 glob
│   ├── query/                 # 统一查询服务门面和编排
│   ├── search_code/           # 混合搜索算法
│   └── grep_code/             # 原始文本搜索算法
└── mcp/
    ├── toolapi/               # MCP 工具注册、Schema、JSON 解码
    ├── httpapi/               # HTTP 传输
    └── jsonrpc/               # JSON-RPC/stdio 传输
```

`tools/contract` 是共享合同包，不是 MCP 包，也不是算法包。请求和响应结构即使带有 JSON tags，也不代表它们属于 MCP。

合同包应按业务能力拆分文件，不能形成无边界的公共类型集合。达到项目规定的单包文件数量上限时，按稳定业务边界拆分子包，而不是新增 `helper` 或 `util` 文件。

## 4. 各层职责

### 4.1 `tools/contract`

负责：

- 工具请求类型和响应类型。
- 节点、边、路径、分页、扫描预算和截断状态。
- 工具错误及其稳定分类。
- 直接调用和 MCP 调用共享的字段语义。

不负责：

- 搜索算法。
- 图遍历实现。
- MCP envelope、JSON-RPC 错误和工具 Schema。
- Eino tool、LLM 文本格式化。

### 4.2 `tools/query`

提供统一的查询服务门面：

```go
type Config struct {
    Store    graph_store.ContextReadPort
    RepoRoot string
}

func NewService(config Config) (*Service, error)

func (s *Service) SearchCode(
    ctx context.Context,
    req contract.SearchCodeRequest,
) (contract.SearchCodeResult, error)

func (s *Service) GrepCode(
    ctx context.Context,
    req contract.GrepCodeRequest,
) (contract.GrepCodeResult, error)
```

服务门面负责：

- 组装底层能力。
- 统一请求校验和默认值。
- 统一调用预算和取消语义。
- 将底层结果转换为共享合同类型。
- 编排搜索、调用图、数据流、文件摘要和审计上下文。

服务门面不负责 MCP JSON 解码，也不返回面向 LLM 的格式化文本。

### 4.3 `tools/search_code`

继续负责：

- 查询词展开。
- 精确、名称、图谱和全文召回。
- 候选去重。
- 分数融合和稳定排序。

它可以被 `tools/query` 调用，也可以被需要更底层能力的 Go 调用方直接使用。

### 4.4 `tools/grep_code`

继续负责：

- 正则编译和匹配。
- 仓库根目录和路径穿越校验。
- glob 过滤。
- 文件大小、文件数量和结果数量限制。
- context 取消和结果截断。

它不依赖 MCP，也不负责生成 LLM 展示文本。

### 4.5 `mcp/toolapi`

只负责：

1. 注册 MCP 工具名称。
2. 生成 MCP 输入 Schema。
3. 解码 JSON 请求。
4. 调用 `tools/query.Service`。
5. 将结构化错误转换为 MCP 错误响应。
6. 记录 MCP 层性能指标。

`mcp/toolapi` 不应重新实现搜索、图遍历或预算控制。

### 4.6 `mcp/httpapi` 与 `mcp/jsonrpc`

只负责传输：

- HTTP 请求和响应。
- JSON-RPC 请求、响应和 stdio 生命周期。
- 请求体大小、连接和优雅退出。

它们不应依赖 mgsast，也不应直接访问图存储。

## 5. MCP 与直接调用示例

### 5.1 直接调用统一服务

```go
service, err := query.NewService(query.Config{
    Store:    store,
    RepoRoot: repoRoot,
})
if err != nil {
    return err
}

result, err := service.SearchCode(ctx, contract.SearchCodeRequest{
    Query:  "authentication",
    Limit:  20,
    Kinds:  []basetypes.NodeKind{basetypes.NodeFunction},
})
```

### 5.2 直接调用专用工具

```go
searcher, err := searchcode.New(store)
hits, err := searcher.Search(ctx, searchcode.Request{Query: "authentication"})

grepper, err := grepcode.New(repoRoot)
matches, err := grepper.Search(ctx, grepcode.Request{Pattern: `exec\.Command`})
```

统一服务适合业务调用；专用工具适合需要底层搜索结果或自定义编排的调用方。

### 5.3 MCP 调用

```text
MCP JSON
  → mcp/toolapi decode
  → tools/contract request
  → tools/query.Service
  → tools/contract result
  → mcp/toolapi encode
```

MCP 和直接调用必须共享同一套核心结果，不允许 MCP 入口另行执行搜索。

## 6. 共享合同迁移结果

查询请求、响应、文件和图查询 DTO 已统一位于 `tools/contract`；`mcp` 不再承载查询领域 contract。
MCP 专有的 JSON-RPC envelope、错误映射和工具 Schema 分别由 `mcp/jsonrpc`、`mcp/httpapi` 和 `mcp/toolapi` 管理。

## 7. `mgsast` 接入策略

`mgsast/auditflow/tools` 不移动到 `codeindex`，因为它包含 Eino 工具适配、审计文件沙箱和多 agent 工具装配。

在 mgsast 中定义面向业务的接口：

```go
type CodeIndexPort interface {
    SearchCode(context.Context, contract.SearchCodeRequest) (contract.SearchCodeResult, error)
    GrepCode(context.Context, contract.GrepCodeRequest) (contract.GrepCodeResult, error)
}
```

当前实现提供 `InProcessCodeIndex`：同进程直接创建 `tools/query.Service`。如未来需要跨进程部署，可在 mgsast 集成层另加 MCP 适配器，但不应改变核心接口。

Eino 工具只依赖 `CodeIndexPort`，负责输入 Schema 和结果格式化，不关心底层是 MCP 还是直接调用。

codeindex 不反向依赖 mgsast；mgsast 的 `CodeIndexPort` 适配器负责生命周期和 Eino 展示转换。

`AuditFSBackend.GrepRaw` 在迁移完成后不再作为 mgsast 的独立搜索入口。若没有其他审计沙箱专用调用，应删除重复搜索路径，而不是复制到 codeindex。

## 8. API 设计约束

1. 所有核心查询方法接收 `context.Context`，禁止使用 `context.Background()` 覆盖调用方上下文。
2. 核心 API 返回结构化结果，不返回 LLM 展示字符串。
3. 所有默认 limit、max depth、scan budget 必须集中定义并有边界测试。
4. 所有工具使用统一错误分类，MCP 层只负责错误编码。
5. 搜索排序分数只能表示召回排序，不得解释为漏洞严重性或安全结论。
6. 结果截断必须明确标记原因，不能让调用方误判为完整扫描。
7. 工具之间共享节点、边和路径 DTO，禁止为 MCP 和直接调用各维护一套结构。
8. 包依赖保持单向：`tools → graph/filesystem abstraction`，`mcp → tools`，`mgsast → mcp 或 tools`。

## 9. 实施阶段

### 阶段一：建立共享合同

- 新增 `codeindex/tools/contract`。
- 将查询 DTO 按能力迁移到 `tools/contract`。
- 删除已无生产调用方的旧查询合同路径。
- 补充合同字段、错误和截断语义测试。

### 阶段二：迁移统一查询服务

- 将查询服务实现统一放在 `codeindex/tools/query`。
- 使用 `tools/contract` 类型。
- 为公共查询方法补充 `context.Context`。
- 继续复用 `tools/search_code` 和 `tools/grep_code`，不复制算法。
- 为直接调用增加服务级测试。

### 阶段三：重构 MCP 入口

- 修改 `mcp/toolapi`，直接依赖 `tools/query`。
- 保留工具名称和 JSON Schema 兼容性。
- `mcp` 入口只负责协议适配，查询服务统一调用 `tools/query`。
- 验证 HTTP、JSON-RPC 和 stdio 入口均调用同一个核心服务。

### 阶段四：接入 mgsast

- 定义 `CodeIndexPort`。
- 增加同进程 `InProcessCodeIndex` 实现。
- 保留 Eino 工具作为 mgsast 适配层。
- 删除重复的本地搜索入口和不再使用的兼容代码。

### 阶段五：清理与验收

- 确认仓库中不再有业务代码依赖旧查询路径。
- 删除无调用方的旧查询服务和查询型合同类型。
- 更新 README、MCP 合同文档和调用示例。
- 执行 codeindex、mgsast 全量测试及 race 测试。

## 10. 验收标准

- 直接 Go 调用和 MCP 调用都能执行 `search_code`、`grep_code`、图查询和数据流查询。
- 两种入口返回相同的结构化结果、错误分类和截断语义。
- `tools` 不依赖 MCP、mgsast、Eino 或 LLM SDK。
- MCP 层没有重复的搜索或图遍历实现。
- mgsast 通过进程内 Go 包实现接入 codeindex，MCP 保持独立外部入口。
- `tools/contract` 承载工具领域核心 DTO；MCP 层只做协议 DTO 映射。
- 所有核心公开函数有单元测试，覆盖正常、边界、错误、取消和截断场景。
