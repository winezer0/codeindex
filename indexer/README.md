# `codeindex/indexer`

## 职责

根包是代码图谱索引流程的公开入口。它维护 `Indexer`、`MultiIndexer`、配置/结果/进度 DTO、资源生命周期，并编排 Phase 0（预扫描）、Phase 1（遍历与解析）、Phase 2（增强）和 Phase 3（解析与发布）。业务实现位于 `internal/*`。

## 不负责

根包不实现源码变换、文件遍历、Pending Dataflow Store、导入图、路由图、身份计算、Scope 校验、增量细节或 Shadow Graph；这些功能由对应内包直接实现。根包也不新增解析状态、候选评分或 Scope 规则。

## 主要类型和 API

- `Indexer`：单仓库索引、增量更新、查询和关闭。
- `MultiIndexer`：多仓库注册、索引和结果组合。
- `IndexConfig`、`RepoConfig`：索引模式、语言和仓库配置。
- `IndexResult`、`MultiIndexResult`、`IndexProgress`：结果、诊断和进度 DTO。
- `New`、`IndexCtx`、`IndexPrecontext`、`IndexLayout`、`Close`：生命周期入口。

## 输入与输出

输入是仓库根目录或已完成的 `precontext.Context`，以及可选的多仓库布局和增量路径。输出是写入 Graph Store 的节点、边、导入绑定、路由事实、Sidecar 和 `IndexResult`。失败时保留原子发布前的已发布图状态。

## 依赖方向与数据流

根包只向下组装 `internal/preparse`、`sourcewalk`、`dataflow`、`importgraph`、`routemap`、`incremental`、`graphboundary`、`identity` 和 `shadow`，内包不得反向依赖根包。典型数据流为：

```text
Phase 0 precontext → sourcewalk → preparse → parser result
    → identity/graphboundary → dataflow/importgraph/routemap
    → Phase 2/3 → shadow drain 或增量原子发布
```

## 测试

```text
go test ./indexer -count=1
go test ./indexer/internal/... -count=1
```

## 限制

索引结果受各语言解析器、Graph Store Scope 能力、SQLite 事务和解析器崩溃隔离能力限制。Shadow 批量大小和内存文件数上限由 `internal/shadow` 配置；语言支持以已注册 parser 为准。默认模式、Go Analysis、UNRS、候选证据和 Dataflow 语义必须与既有实现保持一致。
