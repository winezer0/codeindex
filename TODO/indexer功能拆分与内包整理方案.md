# indexer 功能拆分与内包整理方案

## 1. 目标

在不改变索引阶段语义、解析状态、候选证据和数据流行为的前提下，按业务功能整理 `codeindex/indexer`：

- 优先拆分功能，不以拆分大文件为第一目标；
- 根包不保留被拆出功能的适配层、包装函数或第二套实现；
- 根包仅保留公开 API、依赖组装、生命周期管理和阶段编排；
- 内包不得反向依赖 `indexer`，避免循环依赖；
- 每个包完成后编写中文 `README.md`；
- 保持多语言、Go Analysis、默认模式、Memory Graph 和 SQLite 行为一致。

## 2. 当前边界

当前 `indexer` 根包包含约 38 个生产文件，主要功能包括：

1. Indexer 生命周期和公开入口；
2. Phase 0～Phase 3 索引流程；
3. 文件扫描和 Parser 前处理；
4. Scope、CodeUnit 和 BuildIdentity；
5. ImportBinding 和导入目标解析；
6. 路由事实生成；
7. Pending Dataflow 管理；
8. 增量索引；
9. Shadow Graph 和快照发布；
10. 结果、质量和性能统计。

已有独立包：

- `indexer/buildidentity`：构建身份解析；
- `indexer/language`：语言相关 CodeUnit 能力。

这两个包不重新复制或改造成同职责内包。

## 3. 根包职责

`indexer` 根包只保留以下内容：

- `Indexer`、`MultiIndexer` 及其公开构造函数；
- `IndexConfig`、`IndexResult`、`IndexProgress` 等公开 DTO；
- `IndexCtx`、`IndexPrecontext`、`IndexLayout` 等公开入口；
- 生命周期、关闭、并发资源管理；
- Phase 0～Phase 3 的执行顺序；
- 内包依赖的组装和参数传递；
- 多仓库结果组合。

根包不保留以下形式的迁移兼容代码：

```go
func (idx *Indexer) oldFunction(...) {
    internalpkg.New(...).Run(...)
}
```

如果一个功能已经移动到内包，阶段流程直接调用内包的正式 API。根包中的公开入口只能负责组合，不得重新实现该业务规则。

## 4. 目标内包

### 4.1 `indexer/internal/preparse`

负责 Parser 前的源码处理和语言识别。

迁移范围：

- `transform.go` 中的 `transformPipeline`；
- `contentTransform` 和 `preParseTransform`；
- BOM 清理；
- C# 条件编译指令空格化；
- Shebang 和扩展名语言识别；
- Contract-only 文件语言识别；
- 源码变换顺序和失败回退。

不负责：

- Parser 调用；
- 节点和边写入；
- Resolver；
- Scope 规范化。

包 API 应直接接收语言检测器或 Parser Registry 能力，不依赖 `*Indexer`。

### 4.2 `indexer/internal/sourcewalk`

负责索引文件发现和过滤。

迁移范围：

- `walk.go` 中的文件遍历；
- 文件大小限制；
- 排除规则；
- 支持语言过滤；
- `walkedFile`、`skippedFile`、`walkResult` 等扫描结果。

包 API 应通过输入结构接收根目录、文件限制、排除策略和语言检测函数。

### 4.3 `indexer/internal/dataflow`

负责待处理 Dataflow 事实及其可靠存储。

迁移范围：

- `pending_store.go` 的 Store 实现；
- 内存上限和 Spill；
- 批量处理；
- Reset、Close 和取消处理；
- `pending_dataflow.go` 中的事实整理和数据流边分离逻辑。

必须继续实现已有的 `resolver/pipeline.PendingDataflowStore` 接口。

不负责：

- 新增解析状态；
- 重新设计候选评分；
- Resolver 调度策略；
- 数据流类型推断规则。

### 4.4 `indexer/internal/importgraph`

负责导入关系、导入绑定和导入目标节点。

迁移范围：

- `import_bindings.go` 的 Parser Import Fact 转换；
- `import_binding_units.go` 的目标 CodeUnit 查找；
- Import Alias 和标准库分类；
- Go Analysis 导入绑定持久化；
- Phase2 中模块绑定依赖投影的实现部分；
- Phase3 中 Go 导入绑定物化的实现部分。

模块依赖构建和 Reconcile 继续复用 `enrich/modulelink`，不在本包复制。

### 4.5 `indexer/internal/routemap`

负责项目级路由事实。

迁移范围：

- `route_map.go`；
- `route_map_facts.go`；
- 路由快照；
- Callable 和 Handler 查找；
- 路由节点、Contract 节点和边生成；
- 路由元数据合并和去重；
- 路由运行模式判断。

包 API 直接接收模块信息、文件信息、节点快照和图写入能力，不依赖 `*Indexer`。

### 4.6 `indexer/internal/incremental`

负责增量索引生命周期。

迁移范围：

- `incremental.go`；
- `incremental_current.go`；
- `incremental_dependencies.go`；
- `incremental_reindex.go`；
- `incremental_snapshot.go`。

主要职责：

- 失效文件计算；
- 依赖文件和包扩展；
- 受影响节点查找；
- 增量解析；
- 临时图构建；
- Sidecar 快照合并；
- 增量结果发布。

本包可以依赖 `internal/shadow`，但 `internal/shadow` 不得依赖本包。

### 4.7 `indexer/internal/graphboundary`

负责图写入边界、Scope 校验和规范化。

迁移范围：

- `scoped_writer.go`；
- `scope_validate.go`；
- `scope_registration.go`；
- `candidate_scope.go`。

必须保持以下规则：

- Node Scope 规范化；
- Edge Source Scope 规范化；
- External Target Scope 不被错误改写；
- Candidate Metadata ID 与节点重写同步；
- 所有 Graph Mutation 在写入前完成校验。

本包不能引入新的 Scope 规则，只能集中已有规则。

### 4.8 `indexer/internal/identity`

负责身份计算，不负责图写入。

迁移范围：

- `code_unit.go` 中的 CodeUnit 计算；
- `identity_context.go` 中的身份应用规则；
- `prefixer.go` 中的节点身份重写；
- Access Scope 和 Friend Project 计算；
- BuildIdentity 结果应用。

职责边界：

```text
identity       计算节点应该具有什么身份
graphboundary  将身份写入节点和边，并执行写入校验
```

本包继续复用已有的 `buildidentity`、`language` 和 `scope` 包。

### 4.9 `indexer/internal/shadow`

负责大规模索引的临时图和原子发布。

迁移范围：

- `shadow.go`；
- `repository_projection.go`。

主要职责：

- Shadow Graph 创建；
- Repository Projection；
- Graph Swap；
- 批量 Drain；
- SQLite BulkLoad；
- 失败恢复和原子发布。

必须保持现有内存上限、批量大小、回滚行为和 Memory/SQLite 一致性。

## 5. 暂不拆分的功能

以下内容暂时留在根包：

- `result.go`：包含公开结果 DTO；
- `indexcfg.go`：包含公开配置类型；
- `progress.go`：包含公开进度类型；
- `performance.go`：当前统计规模较小；
- `semantic_config.go`、`semantic_store.go`：属于 Semantic Manager 适配配置，暂不单独建包；
- `phase_0_prescan.go`～`phase_3_resolve.go`：保留作为流程入口，不移动整个阶段。

暂不拆分不代表保留重复实现；根包中的这些功能仍可直接调用已经拆出的内包 API。

## 6. 依赖方向

目标依赖方向：

```text
indexer
  ├── internal/sourcewalk
  ├── internal/preparse
  ├── internal/identity
  ├── internal/graphboundary
  ├── internal/importgraph
  ├── internal/dataflow
  ├── internal/routemap
  ├── internal/incremental
  └── internal/shadow
        └── graph_store / scope / parser / resolver
```

约束：

1. 内包不得导入 `indexer`；
2. 内包之间只保留单向依赖；
3. 领域规则归属唯一包；
4. 根包不保留旧实现包装层；
5. 不通过新增 `helper`、`util`、`common` 包规避边界设计。

## 7. 实施顺序

### 第一阶段：边界清晰的功能

1. `internal/preparse`；
2. `internal/sourcewalk`；
3. `internal/routemap`；
4. `internal/dataflow`。

### 第二阶段：核心解析能力

5. `internal/importgraph`；
6. `internal/identity`。

### 第三阶段：生命周期和写入边界

7. `internal/graphboundary`；
8. `internal/incremental`；
9. `internal/shadow`。

每次只迁移一个完整功能域。迁移完成后删除根包中的旧实现，Phase 流程直接调用内包 API。

## 8. README 文档要求

以下包都必须有中文 `README.md`：

- `indexer`；
- `indexer/buildidentity`；
- `indexer/language`；
- 每个新增的 `indexer/internal/*` 包。

每个 README 统一包含：

1. 包的职责；
2. 不负责的内容；
3. 主要类型和 API；
4. 输入和输出；
5. 依赖方向；
6. 数据流或调用关系；
7. 测试命令；
8. 性能、可靠性或语言支持限制。

README 应在对应包 API 稳定后编写，不生成模板化空文档。

## 9. IDE 整理规范

IDE 只用于机械迁移和符号修复，不替代包边界设计。

每个功能域的操作顺序：

1. 创建目标内包；
2. 在目标包建立正式 API 和输入结构；
3. 使用 GoLand Move 或 VS Code `gopls` 移动实现；
4. 删除根包重复实现；
5. 自动整理 Import；
6. 检查依赖方向和循环依赖；
7. 编写该包中文 README；
8. 运行包级和全量测试。

禁止仅通过拖动文件完成迁移后，再用根包包装旧逻辑作为长期方案。

## 10. 验收标准

### 结构验收

- 根包不包含已迁移功能的重复实现；
- 内包不依赖根包；
- `go list ./...` 无循环依赖；
- 每个包有中文 README；
- 业务职责可以通过包名和 README 明确判断。

### 行为验收

- 默认模式解析结果不退化；
- Go Analysis 模式解析结果不退化；
- 多语言 ImportBinding、路由、CodeUnit 和 Scope 行为不变；
- Memory Graph 和 SQLite 结果一致；
- 当前 UNRS、候选证据和解析状态统计不增加异常项；
- 保留现有失败诊断测试作为回归测试。

### 性能验收

- 不引入全图重复扫描；
- 不引入无界队列；
- Pending Dataflow 仍受内存和 Spill 限制；
- 增量索引不退化为全量索引；
- Shadow Graph 的批量写入和回滚语义不变。

## 11. 风险控制

1. 先迁移纯函数和已有接口实现，再迁移依赖 `Indexer` 状态的逻辑；
2. 所有跨包输入使用结构体，不增加大量位置参数；
3. 一个业务规则只保留一个权威实现；
4. 不新增解析状态、可信度评分或候选评价机制；
5. 每个功能域独立完成测试和 README 后再进入下一个功能域；
6. 发现内包需要导入根包时，回退并重新设计接口，不允许通过循环依赖解决。
