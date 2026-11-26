# `PersistEdgeAttributes` 接入实施状态与后续建议

## 1. 当前结论

边属性持久化的一致性缺陷已经修复。SQLite 后端查询得到的是脱离数据库的边副本，生产代码修改非身份字段后，现在会在关键
resolver 和 enrich 路径显式写回数据库。

本次采用基于现有接口的增量修复，没有拆分可选能力接口，也没有新增批量属性持久化接口。这两项不影响正确性，暂不建议在缺少性能数据的情况下实施。

## 2. 实现状态

| 项目          | 状态  | 说明                                            |
|-------------|-----|-----------------------------------------------|
| 接口定义        | 已实现 | `MutationWriter.PersistEdgeAttributesContext` |
| Memory 后端   | 已实现 | 图保存活边指针，因此持久化操作为 no-op                        |
| SQLite 后端   | 已实现 | 按完整边键更新所有已存储的非身份字段                            |
| resolver 接入 | 已完成 | 覆盖同目标解析、Meta 清理、回滚、外部调用和跨仓解析等路径               |
| enrich 接入   | 已完成 | 覆盖 importlink 和 tsaliaslink 等属性更新路径           |
| 批量属性持久化     | 未实现 | 当前正确性不依赖该能力，仅可能影响大规模写入性能                      |
| 可选能力接口拆分    | 未实现 | 当前所有写后端均能满足 `MutationWriter`，拆分收益有限           |

## 3. 根因与接口边界

Memory 图的查询通常返回图内边指针，修改字段后可以直接观察到。SQLite 查询通过 `scanEdge` 反序列化数据库行，返回的是边副本：

```text
SQLite row -> scanEdge -> *basetypes.Edge copy
```

因此 SQLite 边的非身份字段变化必须显式持久化。

接口职责如下：

| 变化类型                                                                      | 使用方式                           |
|---------------------------------------------------------------------------|--------------------------------|
| `To`、`From`、`Kind`、文件位置等身份变化                                              | `ReindexEdge` / `ReindexEdges` |
| `Source`、`Confidence`、`ConfidenceLabel`、`Origin`、`CrossRepo`、`Via`、`Meta` | `PersistEdgeAttributesContext` |
| 身份和属性同时变化                                                                 | 先构造完整新边，再通过重索引流程写入             |

`SetEdgeProvenance` 仍只负责来源等级变化，不能替代完整属性持久化。

## 4. 已接入路径

| 路径                                  | 修复内容                                |
|-------------------------------------|-------------------------------------|
| `resolver/resolve.go`               | 区分身份变化和同身份属性变化，并持久化 Meta 清理及数据流属性提升 |
| `resolver/rebind_receiver_calls.go` | 目标未变化时仍持久化解析属性                      |
| `resolver/passes/resolve_guard.go`  | 持久化回滚后的置信度和来源                       |
| `resolver/passes/external_calls.go` | 持久化规范化和同目标外部调用属性                    |
| `resolver/passes/builtins_lang.go`  | 在重索引前设置完整属性，并覆盖同目标情况                |
| `resolver/crossrepo/resolve.go`     | 持久化跨仓标记、候选 Meta、置信度和来源              |
| `enrich/importlink/files.go`        | 持久化歧义候选 Meta                        |
| `enrich/tsaliaslink/resolve.go`     | 在重索引前设置完整属性                         |

## 5. SQLite 更新范围

`PersistEdgeAttributesContext` 使用边的完整逻辑键定位记录：

- `from_id`
- `to_id`
- `kind`
- `file_path`
- `line`

写回字段包括：

- `source`
- `confidence`
- `confidence_label`
- `origin`
- `cross_repo`
- `via`
- `meta`

无匹配记录时保持 no-op 语义；Meta 编码或数据库写入错误通过现有错误路径返回。

## 6. 测试结果

新增测试覆盖：

- SQLite 修改属性后关闭并重开数据库，属性保持一致；
- Memory 后端活边修改契约；
- resolver Meta 清理和同目标数据流属性提升；
- guard 回滚、语言内置函数和外部调用规范化；
- 跨仓解析候选 Meta 与 `CrossRepo`；
- importlink 歧义候选和 tsaliaslink 重定向。

当前验证结果：

- 受影响的 12 个包共 388 项测试全部通过；
- 受影响模块 `go vet` 通过；
- 全量测试 1836 项通过、6 项失败；失败来自工作树模块定位和 Windows 沙箱目录权限，与本次修改无关；
- `git diff --check` 通过。

## 7. 批量接口是否需要实现

当前不需要。单边持久化已经满足正确性要求，批量接口属于性能优化。仅在出现以下证据时建议实施：

- 单次解析产生数千至数万次属性更新；
- SQLite 写入耗时在解析流程中占比较高；
- WAL、磁盘写入或锁竞争明显增加；
- 基准测试证明事务批处理能产生实际收益。

如需实施，应使用事务和合理分块，并保证 `PersistEdgeAttributesBatch(nil)` 为安全 no-op。

## 8. 接口拆分是否需要实现

当前不建议。现有 Memory 和 SQLite 写后端都能满足 `MutationWriter`，拆成可选 `EdgePersister` 会增加类型断言和分支处理，但没有带来直接的正确性收益。

只有在新增只读、overlay 或第三方后端，且这些后端无法合理实现属性写入时，再考虑拆分可选能力接口。接口拆分与批量优化不需要绑定实施。

## 9. 最终状态

按“基于当前代码增量修复、不进行深度重构”的实施范围，本问题可以认定为已修复完毕。批量接口和可选能力接口拆分作为有明确性能或扩展需求时的后续优化，不属于当前修复的阻塞项。
