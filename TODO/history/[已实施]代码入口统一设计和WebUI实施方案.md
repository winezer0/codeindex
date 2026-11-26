# 代码入口统一设计和 WebUI 实施方案

> 2026-11-08 查询入口更新：WebUI 已通过共享 CodeIndex Session 直接调用 `FindEntrypoints`，使用原生 finding 与 HTTP 分页展示；原 Graphprov 入口 DTO/接口、SQLite 实现与升级层转发已删除。本文识别逻辑及历史验收保留，旧文件清单仅作实施历史。迁移收口见 [Graphprov 移除方案](../../mgsast/TODO/[已实施]Graphprov移除与CodeIndex统一查询实施方案.md)。

## 1. 范围

本方案只处理“代码入口”识别和 WebUI 展示，不修改代码热点的评分、排序、筛选和可达性逻辑。

本阶段不修改：

- `codeindex/tools/query/advanced.go` 中的热点实现；
- `mgsast/webui/frontend/src/pages/hotspots_page.tsx`；
- `/api/codegraph/hotspots` 接口及其返回结构。

## 2. 当前问题

当前入口点存在三套来源：

1. 解析阶段向 Node Meta 写入 `entry_points`；
2. 解析阶段创建 `framework_entry` 合成边；
3. 查询阶段额外判断 Go `main` 函数。

相关位置：

- [phase1.go](../indexer/phase1.go) 调用入口检测；
- [separser/entrypoints/common.go](../separser/entrypoints/common.go) 写入 Meta 和合成边；
- [tools/query/analysis.go](../tools/query/analysis.go) 读取 Meta 和 `framework_entry`；
- [tools/query/advanced.go](../tools/query/advanced.go) 的热点查询仍依赖旧入口数据。

问题是入口点事实重复保存，API 注解还可能同时通过注解规则和 `Provides` 被重复识别。

## 3. 总体设计

采用“原始解析事实 + 统一入口解析器”的模型：

```text
Node 基础信息
       +
Provides、Annotated、Extends、Implements 等原始关系
       ↓
EntrypointResolver
       ↓
统一、去重、可解释的代码入口结果
```

入口点是查询阶段的派生结果，不作为独立事实持久化。

最终不新增：

- `entrypoint_facts` 表；
- `entry_points` 语义 Meta；
- `framework_entry` 合成边。

解析器可以保留原始注解、框架、路径和签名信息，但这些信息不能直接保存“这是入口点”的结论。

## 4. 入口点判断规则

### 4.1 API 入口

以 `Provides` 为唯一依据。当前关系方向为：

```text
代码处理函数 ──Provides──> Route/Contract
```

因此 API 入口节点取 `Provides.From`。

`@GetMapping`、`@PostMapping`、`@Route`、JAX-RS、FastAPI、Flask、Express 等注解只负责生成 `Provides`，入口解析器不再重复读取。

### 4.2 可执行入口

从 Node 基础字段推导：

- Go：`package == main` 且函数名为 `main`；
- Java、C#、Rust：符合语言规则的 `main`；
- CLI 或脚本约定入口。

不能只按函数名 `main` 判断，应结合语言、包名、签名和路径。

### 4.3 非 API 运行时入口

通过已有注解关系、框架信息和路径约定识别：

- `@Scheduled`、`@EventListener`、`@KafkaListener`；
- `@PostConstruct`、`@PreDestroy`；
- Celery task、插件回调和 Hook；
- Next.js 页面和路由文件；
- Alembic migration；
- ASP.NET Host。

API 注解不在此类中重复处理。

### 4.4 测试入口

测试入口单独分类为 `test`，默认不与生产入口混合：

- Go `TestXxx`；
- JUnit；
- pytest；
- Rust `#[test]`。

### 4.5 不作为入口

以下条件不能单独判定入口：

- 普通导出函数；
- 零入度函数；
- `@Service`、`@Component`；
- 普通注解；
- 仅因为调用量高的函数。

## 5. CodeIndex 后端修改

### 5.1 新增统一 Resolver

新增：

```text
codeindex/tools/query/entrypoint_resolver.go
codeindex/tools/query/entrypoint_resolver_test.go
```

职责：

- 读取指定作用域内的 Node 和关系；
- 按规则识别入口点；
- 按 Node ID 去重；
- 合并多个入口证据；
- 支持项目、包、语言和测试过滤；
- 不修改 Node、Edge 或数据库。

建议接口：

```go
type EntrypointResolver interface {
    Resolve(context.Context, EntrypointQuery) (EntrypointResult, error)
}
```

### 5.2 入口结果结构

扩展 `codeindex/tools/contract/types.go`：

```go
type EntrypointEvidence struct {
    Type       string `json:"type"`
    Detail     string `json:"detail,omitempty"`
    SourceNode string `json:"source_node,omitempty"`
    EdgeKind   string `json:"edge_kind,omitempty"`
}

type EntrypointFinding struct {
    Node     NodeInfo              `json:"node"`
    Kinds    []string              `json:"kinds"`
    Evidence []EntrypointEvidence `json:"evidence,omitempty"`
}
```

同一个 Node 只返回一条记录，多个来源合并到 `Evidence`。

### 5.3 改造 `FindEntrypoints`

修改：

```text
codeindex/tools/query/analysis.go
```

具体修改：

- 删除对 `entrypoints.EntryPointKinds(node)` 的直接依赖；
- 删除对 `framework_entry` 入边的直接依赖；
- `FindEntrypoints` 改为调用统一 Resolver；
- API 入口从 `Provides.From` 生成；
- Go `main` 和运行时规则统一进入 Resolver；
- 保留现有作用域、语言、包、测试和预算参数；
- 结果按 Node ID 稳定排序。

### 5.4 整理 `separser/entrypoints`

现有目录：

```text
codeindex/separser/entrypoints/
```

第一阶段将 Alembic、Next.js、ASP.NET、Java 的判断逻辑整理为无副作用规则，只返回入口证据，不修改 `ExtractionResult`。

第二阶段在热点完成迁移后，删除：

- `addEntryPoint`；
- `runtimeNode`；
- `frameworkEntryEdge`；
- `MetaEntryKinds`；
- `Detect` 对 Node Meta 和 ExtractionResult 的写入。

### 5.5 过渡兼容

由于当前热点仍读取旧入口数据，本阶段暂时保留 `phase1.go` 的旧写入流程、`entry_points` Meta 和 `framework_entry` 边。

但是新的 `FindEntrypoints` 和 WebUI 入口页面不得读取这些旧字段。

待热点迁移后，再删除 `detectEntrypoints`、`EntryPointCount` 以及历史入口数据清理逻辑。

## 6. WebUI 后端修改

### 6.1 新增 Provider 能力

新增：

```text
mgsast/graphprov/entrypoint.go
mgsast/graphprov/sqlite/entrypoint.go
```

定义 `GraphEntrypointProvider`，负责按作用域查询代码入口。SQLite Provider 使用现有只读会话调用 CodeIndex 的
`FindEntrypoints`，不得在 mgsast 中重新实现入口判断。

同时补充：

- `mgsast/graphprov/sqlite/provider.go` 的能力断言；
- `mgsast/graphprov/upgrade` 的能力转发；
- 组合 Provider 的能力测试。

### 6.2 新增 HTTP 接口

修改：

```text
mgsast/webui/routes.go
```

新增：

```http
GET /api/codegraph/entrypoints
```

支持参数：

```text
workspace_id
repo_prefix
project_id
scope_id
package
language
include_tests
page
page_size
```

建议新增独立处理文件：

```text
mgsast/webui/entrypoint_routes.go
mgsast/webui/entrypoint_routes_test.go
```

返回结构与节点信息分页保持一致：

```json
{
  "items": [{
    "node": {},
    "kinds": ["api"],
    "evidence": []
  }],
  "total": 1,
  "page": 1,
  "page_size": 100,
  "total_pages": 1,
  "truncated": false
}
```

## 7. WebUI 前端修改

### 7.1 节点信息子页面

不新增顶层工作台菜单，继续使用现有“节点信息”入口：

```text
节点信息
  ├── 节点列表
  ├── 代码入口
  └── UNRS 节点
```

修改：

```text
mgsast/webui/frontend/src/pages/graph_info_page.tsx
```

将当前 `unrs: boolean` 状态改为：

```ts
type NodeInfoTab = 'nodes' | 'entrypoints' | 'unrs'
```

只有 `mode === 'nodes'` 时显示“代码入口”子页面，边信息页面不显示。

### 7.2 新增页面组件

新增：

```text
mgsast/webui/frontend/src/pages/entrypoints_page.tsx
```

职责：

- 调用 `loadEntrypoints`；
- 复用项目、包和作用域选择；
- 提供语言筛选和“包含测试入口”开关；
- 支持分页；
- 点击入口节点后复用 `GraphDetailsPanel`；
- 展示入口类型和入口依据。

表格列：

```text
符号 | 类型 | 文件 | 语言 | 入口依据 | 操作
```

不显示热点分数、可达性扫描、扫描预算等热点字段。

### 7.3 API 和类型

修改：

```text
mgsast/webui/frontend/src/api.ts
mgsast/webui/frontend/src/types.ts
```

新增 `EntrypointEvidence`、`CodeEntrypoint`、`EntrypointResponse` 类型和 `loadEntrypoints` 方法。

`loadEntrypoints` 请求路径为：

```text
/api/codegraph/entrypoints
```

### 7.4 节点详情联动

入口列表选中节点后继续使用现有 `GraphDetailsPanel`。

入口页面不在前端重新判断入口点；入口类型和证据全部使用后端返回结果。

如将来需要在详情面板显示入口信息，应通过属性传入，不应在 `GraphDetailsPanel` 中再次查询或实现入口规则。

### 7.5 国际化

修改：

```text
mgsast/webui/frontend/src/i18n/zh-CN.ts
mgsast/webui/frontend/src/i18n/en-US.ts
```

新增文案：

- `codeEntrypoints`：代码入口；
- `loadingEntrypoints`：正在加载代码入口；
- `entrypointKind`：入口类型；
- `entrypointEvidence`：入口依据；
- `includeTestEntrypoints`：包含测试入口；
- `noEntrypoints`：没有找到代码入口。

## 8. 测试方案

### 8.1 CodeIndex

新增或修改：

```text
codeindex/tools/query/entrypoint_resolver_test.go
codeindex/tools/query/analysis_test.go
```

覆盖：

- `Provides.From` 被识别为 API 入口；
- 只有 `@GetMapping`、没有 `Provides` 时不识别为 API 入口；
- 同一节点多个 `Provides` 只返回一条；
- Go `main` 被识别；
- `@Scheduled`、`@EventListener` 被识别；
- `@Service`、`@Component` 不误判；
- 测试入口按 `IncludeTests` 过滤；
- 没有 `entry_points` Meta 时仍能识别；
- 多种证据合并后 Node ID 不重复。

### 8.2 WebUI 后端

新增 `mgsast/webui/entrypoint_routes_test.go`，覆盖分页、作用域、语言、包、测试参数、Provider 不支持和查询错误。

### 8.3 WebUI 前端

新增或修改：

```text
mgsast/webui/frontend/src/pages/entrypoints_page_test.tsx
mgsast/webui/frontend/src/pages/graph_info_page_test.tsx
mgsast/webui/frontend/src/api_test.ts
```

覆盖子页面显示条件、接口调用、筛选、分页、空状态、入口证据展示、节点详情联动，并确认不请求热点接口。

## 9. 实施顺序

1. 将现有入口规则整理为无副作用规则；
2. 实现 CodeIndex `EntrypointResolver`；
3. 改造 `FindEntrypoints`；
4. 增加 `GraphEntrypointProvider` 和 WebUI HTTP 接口；
5. 在节点信息中增加“代码入口”子页面；
6. 完成后端、前端和多语言测试；
7. 热点迁移完成后，再删除旧 Meta、`framework_entry` 和索引阶段入口统计。

## 10. 验收标准

- 节点信息中存在“代码入口”子页面；
- API 注解不会因注解和 `Provides` 双重判断而重复；
- 新入口查询不依赖 `entry_points` Meta；
- 每个入口 Node 只出现一次，并显示入口依据；
- 节点详情复用现有详情面板；
- 本阶段不改变代码热点页面和热点接口行为；
- 后续可以在不增加第二套入口事实的情况下移除旧 Meta 和 `framework_entry`。
