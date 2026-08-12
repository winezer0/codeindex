# `PersistEdgeAttributes` 接入修复方案

## 1. 当前状态

| 项目 | 当前状态 | 证据 |
|---|---|---|
| 接口定义 | 已加入 `graph_store.Store` | `graph/graph_store/iface_store.go` |
| Memory 实现 | 已实现，但为空操作 | `graph/graph_memory/graph_methods_edge.go` |
| SQLite 实现 | 已实现，更新 `Confidence`、`ConfidenceLabel`、`Origin`、`Via`、`Meta` | `graph/graph_sqlite/store.go` |
| 生产调用 | 未接入 | 当前仅存在实现、接口声明和测试引用 |
| 相关边修改 | 已大量存在 | `resolver/`、`enrich/` 中直接修改边字段 |
| 批量属性持久化 | 未实现 | 当前只有单边 `PersistEdgeAttributes` |

结论：这是“存储能力已实现、业务调用链未接入”的缺口，不应删除接口。

## 2. 根因

Memory 图的查询通常返回图内边指针，直接修改字段即可在后续查询中观察到。

SQLite 查询通过 `scanEdge` 反序列化数据库行，返回脱离数据库的边副本：

```text
SQLite row -> scanEdge -> *basetypes.Edge copy
```

因此以下修改不会自动写回 SQLite：

- `Confidence`
- `ConfidenceLabel`
- `Origin`
- `Via`
- `Meta`

`SetEdgeProvenance` 目前只负责持久化 `Origin`，不能替代完整属性写入。

## 3. 受影响的业务路径

| 路径 | 修改内容 | 当前风险 |
|---|---|---|
| `resolver/resolve.go` | `ReindexEdges` 后清理解析器 Meta | Meta 清理可能无法落盘 |
| `resolver/passes/resolve_guard.go` | 回滚边的 `Confidence`、`Origin` | SQLite 重载后仍可能保留旧可信度 |
| `resolver/candidate_meta.go` | 增删候选集和解析原因 Meta | 候选证据与实时图不一致 |
| `resolver/passes/external_calls.go` | 修改目标、来源、置信度、Origin | 目标变化时部分属性随重插入保存；同目标属性修改不可靠 |
| `enrich/importlink/*.go` | 修改目标、置信度、Origin | 依赖 `ReindexEdges` 的重插入行为，语义不明确 |
| `enrich/tsaliaslink/resolve.go` | 重定向后修改置信度、Origin | 修改发生在 `RewriteEdgeTarget` 之后，需显式持久化 |
| 其他 resolver pass | 直接修改 `Confidence`、`Origin`、`Meta` | SQLite 与 Memory 后端行为不一致 |

## 4. 参考实现对比

参考目录：`_references/gortex-main`。

参考实现将完整属性持久化拆成可选能力 `EdgePersister`，并在以下生产路径调用：

| 参考路径 | 接入方式 |
|---|---|
| `internal/semantic/enricher.go` | 语义确认后调用单边持久化 |
| `internal/semantic/tstypes/engine.go` | AST 确认边后持久化完整属性 |
| `internal/semantic/lsp/graph_batch.go` | 批量持久化 LSP 确认边 |
| `internal/semantic/goanalysis/provider.go` | 批量持久化语义边 |
| `internal/semantic/scip/provider.go` | 批量持久化 SCIP 确认边 |
| `internal/resolver/terminal.go` | resolver 终态属性变更后批量持久化 |

参考实现的核心原则：

1. `SetEdgeProvenance` 只处理来源等级变化。
2. `PersistEdgeAttributes` 处理完整属性包。
3. 大批量修改使用 `PersistEdgeAttributesBatch`，避免逐边 SQLite 事务。
4. Memory 后端不需要真正执行持久化，因为它保存的是活边指针。

## 5. 修复方案

### 5.1 接口调整

将 `PersistEdgeAttributes` 从 `graph_store.Store` 核心接口拆为可选能力：

```go
type EdgePersister interface {
    PersistEdgeAttributes(e *basetypes.Edge)
}

type EdgeBatchPersister interface {
    PersistEdgeAttributesBatch(edges []*basetypes.Edge)
}
```

理由：

- 不要求所有轻量 Reader/overlay 实现承担写入职责；
- 与 `ConstantValueWriter`、`RefFactsWriter` 等能力接口保持一致；
- 允许 Memory 后端不实现，SQLite 后端实现单边和批量版本。

### 5.2 SQLite 实现

保留当前单边实现，并新增批量实现：

- 使用 `UPDATE ... WHERE from_id/to_id/kind/file_path/line` 精确定位；
- 批量操作使用事务并分块，避免 SQLite 参数数量和 WAL 过度增长；
- 更新完整属性：`confidence`、`confidence_label`、`origin`、`via`、`meta`；
- 无匹配行时保持 no-op 语义；
- `Meta` 编码失败必须通过现有错误处理路径暴露，不能静默丢弃。

### 5.3 业务接入

建立统一辅助函数，避免各 resolver pass 重复类型断言：

```go
func persistEdgeAttributes(store graph_store.Store, edge *basetypes.Edge) {
    if persister, ok := store.(graph_store.EdgePersister); ok {
        persister.PersistEdgeAttributes(edge)
    }
}
```

优先接入以下时机：

1. 边确认或置信度升级完成后；
2. `Meta` 候选信息新增或清理后；
3. `resolve_guard` 回滚边属性后；
4. `ReindexEdges` 完成后仍发生非身份字段修改时；
5. 一批 resolver/enricher 处理结束时，优先使用批量接口。

### 5.4 与 `ReindexEdges` 的边界

`ReindexEdges` 负责边身份变化，尤其是 `To` 变化；`PersistEdgeAttributes` 负责同一身份下的属性变化。

| 变化类型 | 应使用的接口 |
|---|---|
| `To`、`From`、`Kind`、文件位置等身份变化 | `ReindexEdge` / `ReindexEdges` |
| `Confidence`、`ConfidenceLabel`、`Origin`、`Via`、`Meta` 变化 | `PersistEdgeAttributes` / 批量版本 |
| 身份和属性同时变化 | 先构造完整新边，再通过统一的重索引流程持久化完整属性 |

不能把“调用了 `ReindexEdges`”视为所有属性都已可靠持久化，尤其是边身份未变化或属性在重索引之后才发生修改的场景。

## 6. SAST 影响

该问题属于图数据一致性缺陷，会导致持久化 SQLite 数据与内存分析结果不同：

- 调用边置信度过期，影响弱证据过滤；
- `Origin`、`ConfidenceLabel` 与实际解析阶段不一致；
- 候选节点、解析原因、跨包范围等 Meta 证据丢失；
- 重启后可能出现漏洞调用链误报或漏报；
- 增量索引和 MCP 查询看到的结果可能不一致。

因此应按高优先级修复，但不建议通过删除接口规避问题。

## 7. 实施顺序

| 阶段 | 内容 | 完成标准 |
|---|---|---|
| P0 | 拆分 `EdgePersister` 能力接口 | `Store` 不再强制所有后端实现该方法 |
| P0 | SQLite 增加批量属性更新 | 单边和批量均支持完整属性落盘 |
| P0 | 接入 resolver 终态和回滚路径 | 关键属性修改后立即或批量落盘 |
| P1 | 接入 import/enrichment 路径 | 重解析后的边属性可重载恢复 |
| P1 | 增加跨后端一致性测试 | Memory、SQLite 的最终边属性一致 |
| P1 | 增加关闭重开数据库测试 | SQLite 重开后属性与写入前相同 |

## 8. 验收标准

- SQLite 中修改边的 `Confidence`、`ConfidenceLabel`、`Origin`、`Via`、`Meta` 后，关闭并重新打开数据库，值保持一致。
- `SetEdgeProvenance` 不覆盖或清空其他属性。
- `ReindexEdges` 修改目标后，完整属性保持不变。
- `PersistEdgeAttributesBatch(nil)` 是安全 no-op。
- resolver 回滚和 Meta 清理在 SQLite 后端可被重新加载验证。
- Memory 后端与 SQLite 后端通过相同存储契约测试。
- 生产代码不再直接依赖“修改 detached edge 后自动持久化”的假设。

## 9. 当前不应采用的方案

| 方案 | 不采用原因 |
|---|---|
| 删除 `PersistEdgeAttributes` | 会掩盖 SQLite detached copy 的一致性问题 |
| 只扩大 `SetEdgeProvenance` | 仍无法覆盖 `Confidence`、`Meta`、`Via` |
| 所有地方都调用单边持久化 | 大批量 resolver 会产生大量 SQLite 更新开销 |
| 让 SQLite 查询返回可变数据库对象 | 破坏存储封装，且无法安全表达事务边界 |
| 仅依赖 `ReindexEdges` | 无法覆盖身份不变的属性更新和重索引后的 Meta 修改 |
