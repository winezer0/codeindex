# 依赖模块边 Canonical 修复实施方案

## 1. 背景

索引项目在 Phase 2 enrichment 阶段失败：

```text
persisted edge endpoint is not canonical:
kind=depends_on_module
```

失败边的目标 ID 不包含 `ScopeID`，而图中实际存在的模块节点 ID 包含同一个 `ScopeID`。两者业务身份相同，但持久化主键不同。

涉及调用链：

```text
dbgen.Generate
→ Indexer.Phase2EnrichGraph
→ enrich.Run
→ modulelink.Materialize
→ LinkModuleImportsIn
→ scopedWriter.AddEdgeContext
→ ValidateScopedEdgeEndpoints
```

关键文件：

- `codeindex/enrich/modulelink/materialize.go`
- `codeindex/enrich/modulelink/imports.go`
- `codeindex/enrich/modulelink/artifacts.go`
- `codeindex/indexer/scoped_writer.go`
- `codeindex/precontext/manifest/scanner.go`

## 2. 第一性原理与根因

持久化图必须满足以下不变量：

```text
Edge.From 必须等于某个 Node.ID
Edge.To   必须等于某个 Node.ID，或是合法的 canonical UNRS target
```

节点 ID 是节点完整身份的编码：

```text
Node.ID = F(kind, package, version, scope, ...)
```

当前流程存在两条不一致的身份路径：

```text
模块节点：
原始模块节点
→ scopedWriter 补充 ScopeID
→ 重新计算 Node.ID

依赖边：
import 节点
→ manifest.ModuleNodeID 重新生成无 ScopeID 的目标 ID
→ 写入边
```

结果是：

```text
Edge.To  = 无 ScopeID 的模块 ID
Node.ID  = 带 ScopeID 的模块 ID
```

因此问题本质是“节点规范化后，边仍引用规范化前的身份”，不是 YAML 依赖缺失，也不是 YAML 解析错误。

需要区分两类目标：

| 目标类型 | ID 形式 | `ScopeID` 要求 | Node 是否必须存在 |
|---|---|---|---|
| 已解析模块 | `NODE::...` | scoped graph 中必须存在 | 必须存在 |
| 未解析模块候选 | `UNRS::...`，`NodeKind=module` | 可以未知 | 不要求存在 |
| 查询期候选分支 | 临时 projection edge | 不适用 | 不持久化 |

因此，本方案禁止的是“无 `ScopeID` 的已解析 `NODE` 模块目标”，不是禁止所有 `UNRS` 目标。

## 3. 修复目标

1. `depends_on_module` 边必须引用已物化模块节点的最终 `Node.ID`。
2. 模块目标必须保留其真实 scope，不能由通用边归一化逻辑盲目猜测。
3. scoped graph 中，已解析的 `NODE` 类型模块目标必须带正确的 `ScopeID`；canonical `UNRS` 目标可以在 scope 未知时保留空 `ScopeID`。
4. 保持现有节点 ID 编码方式，不新增第二套 canonical ID 生成器。
5. 不修改 SQLite schema，不引入旧 ID 与新 ID 的双写兼容层。

## 4. 推荐设计

### 4.1 以已物化节点为唯一事实来源

`BuildGraphArtifacts` 生成模块节点后，先通过 `AddBatchContext` 写入图。该调用完成后，`scopedWriter` 已将模块节点规范化，节点对象中的 `ID` 即最终 canonical ID。

后续 `LinkModuleImportsIn` 不再调用：

```go
manifest.ModuleNodeID(spec.Ecosystem, spec.Path, spec.Version)
```

而是使用已物化模块节点建立的映射：

```text
(Ecosystem, PkgName, Version)
→ canonical module Node.ID
```

### 4.2 目标索引的生命周期

建议将依赖物化改为返回目标索引：

```text
materializeDependencySpecs
→ AddBatchContext
→ 构造 module target index
→ 返回 index
```

随后：

```text
Materialize
→ materializeDependencySpecs
→ materializeWorkspaceContext
→ collectImportNodes
→ linkModuleImportsWithTargets
```

目标索引应只包含本次 manifest 物化产生的 `KindModule` 节点，避免从全图中模糊匹配同名模块。

### 4.3 模块身份键

身份键至少包含：

```text
Ecosystem
PkgName
Version
```

不能只按包名匹配，否则不同版本的依赖可能错误合并。

### 4.4 缺失和歧义处理

在 scoped graph 中：

- 找不到模块目标：返回 `module dependency target is not materialized`；
- 同一模块身份对应多个不同 canonical ID：返回 `module dependency target is ambiguous`；
- 已解析目标不允许回退到无 `ScopeID` 的基础 `NODE` ID；
- 未解析目标可以保留为 canonical `UNRS`，但不得物化为伪节点。

这样可以在边写入前报告真实原因，而不是延迟到最终图审计阶段才失败。

### 4.5 UNRS 与 ScopeID 边界

`UNRS` 是边上的未解析目标，不是持久化节点。其 scope 有三种状态：

1. parser context 已知 project 时，填入对应 `ScopeID`；
2. 目标包或 project 无法唯一确定时，`ScopeID` 可以为空；
3. resolver 唯一确定目标后，必须将边 retarget 为实际存在的、带正确 `ScopeID` 的 `NODE`。

如果多个 scope 中都存在候选模块，不得任意选择一个模块节点。应继续保留 canonical `UNRS`，或仅在查询阶段生成受限的候选分支。候选分支不得持久化。

`depends_on_module` 若使用 `UNRS` 表示未解析模块，`ToNode.NodeKind` 必须仍为 `module`，以满足边语义契约。

## 5. 具体实施步骤

### 步骤一：增加模块目标索引

修改 `codeindex/enrich/modulelink/materialize.go`：

1. 让 `materializeDependencySpecs` 返回本批次生成的模块节点或目标索引；
2. 在 `AddBatchContext` 完成后读取节点的最终 `ID`；
3. 只为 `KindModule` 节点生成索引；
4. 校验模块节点的字段与其 ID 一致。

### 步骤二：拆分模块边链接实现

修改 `codeindex/enrich/modulelink/imports.go`：

1. 保留现有公开入口，避免不必要的 API 破坏；
2. 增加内部的 `linkModuleImportsWithTargets`；
3. 由内部函数接收 canonical module target index；
4. 创建 `depends_on_module` 边时直接设置最终模块 `Node.ID`；
5. 保留 source import 节点的原始 scope 信息和边元数据。

### 步骤三：保持通用 scope 行为不变

不修改 `codeindex/indexer/scoped_writer.go` 中的通用 `normalizeScopedEdge`：

- 跨 project 或跨 workspace 的合法 target 不能被无条件重定位到 source scope；
- 依赖模块的 target scope 应由模块节点本身决定；
- 不能通过放宽 `ValidateScopedEdgeEndpoints` 来掩盖错误。

### 步骤四：增加边界校验

在模块边写入前检查：

```text
target ID 非空
若 target 是 NODE：必须是 resolved canonical ID，且存在于模块目标索引
若 target 是 UNRS：必须是 canonical unresolved target，允许不存在对应 Node
```

必要时调用已有的 `ValidateScopedEdgeEndpoints` 做最终一致性验证。

## 6. 测试方案

### 6.1 modulelink 单元测试

文件建议：

```text
codeindex/enrich/modulelink/imports_test.go
codeindex/enrich/modulelink/materialize_test.go
```

覆盖：

1. scoped import → scoped module；
2. `Edge.To == moduleNode.ID`；
3. 模块版本不同不能混淆；
4. 模块目标缺失时返回明确错误；
5. 同一身份存在多个目标时返回歧义错误；
6. `UNRS` 模块目标允许缺失 `ScopeID`；
7. `UNRS` 不会创建持久化 Node；
8. unscoped 测试 fixture 不被无意破坏。

### 6.2 真实 Go 回归测试

构造包含以下内容的 fixture：

```text
internal/embeds/embeds.go
import yaml "gopkg.in/yaml.v3"
go.mod requires gopkg.in/yaml.v3 v3.0.1
```

验证：

- Phase 2 enrichment 成功；
- 存在 `depends_on_module` 边；
- 边目标等于带 scope 的模块节点 ID；
- Phase 3 graph audit 成功。

### 6.3 后端测试

至少覆盖：

- Memory graph；
- SQLite graph；
- 增量索引 staging graph。

### 6.4 最终不变量测试

对最终快照执行：

```text
ValidateFinalGraphSnapshot(nodes, edges)
```

并确认不存在以下情况：

- 已解析的 `depends_on_module` 目标是无 scope 的 `NODE` ID；
- 边目标只存在弱匹配候选，不存在精确节点；
- 节点 ID 与节点字段不一致。

同时确认以下情况仍然合法：

- `Edge.To` 是 canonical `UNRS` 且 `ScopeID` 为空；
- `UNRS` 目标没有对应的持久化 Node；
- 未解析目标不会被错误提升为某个 scope 下的模块节点。

## 7. 不采用的方案

### 7.1 修改 `manifest.ModuleNodeID` 为全局带 scope

不采用。该函数还用于预上下文和中间 artifact ID，直接修改会扩大影响范围。

### 7.2 在 `normalizeScopedEdge` 中统一重写 target

不采用。通用 writer 无法判断 target 是否属于 source scope，可能破坏合法跨 scope 边。

### 7.3 仅使用 source 的 ScopeID 重建 target

可作为临时热修复，但不作为最终方案。模块节点的归属 scope 应由已物化模块节点决定，而不是由边生成处猜测。

### 7.4 放宽持久化校验

不采用。校验错误揭示的是身份不一致，放宽后会产生不可可靠查询的图数据。

这里的校验边界应保持为：

- `NODE` target：必须存在且身份完整；
- `UNRS` target：必须 canonical，但允许尚未存在 Node。

## 8. 数据库与发布策略

本修复不改变 schema，也不需要 ID 迁移脚本。

已生成但 Phase 2 失败的数据库不应手工补边，应通过完整索引流程重建。修复后的增量更新仍应先通过现有分析契约和图身份校验。

## 9. 验收标准

满足以下条件后，方案视为完成：

1. `gopkg.in/yaml.v3` 回归场景完整索引成功；
2. 所有 scoped、已解析的 `depends_on_module` 边的 `Edge.To` 都能精确命中带 scope 的 `Node.ID`；
3. 未解析模块候选仍可使用 canonical `UNRS`，且允许 `ScopeID` 未知；
4. `UNRS` 不会被写入 Node 表，也不会被错误转换为任意候选模块；
5. `ValidateFinalGraphSnapshot` 通过；
6. Memory、SQLite、增量 staging 测试通过；
7. 未新增第二套 Node ID 编码规则；
8. 未修改 SQLite schema；
9. 现有跨 scope 边行为保持不变。
