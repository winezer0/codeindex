# Provides 数据库唯一约束实施方案

## 目标

将持久化 `EdgeProvides` 的逻辑身份统一定义为：

```text
From + To + Kind
```

同一组 `From`、`To`、`Kind` 在数据库中只保留一条 `EdgeProvides`。来源文件、行号、置信度和来源层级属于证据字段，不参与逻辑身份。

本方案只针对 `EdgeProvides`，不改变 `EdgeCalls`、`EdgeReads`、`EdgeWrites` 等其他事实边的身份规则。

## 实施策略

优先在统一写入层实现合并，再增加数据库约束作为最后防线。

写入层必须覆盖：

- `AddEdgeContext`
- `AddBatchContext`
- SQLite Shadow Load 的批量写入
- `ReindexEdgeByKeyContext`
- `ReindexEdgesContext`
- 内存图和 SQLite 图的对应入口

写入重复 `EdgeProvides` 时：

1. 保留一条已有逻辑边；
2. 使用更高优先级的 `Origin`；
3. 使用更高的 `Confidence`；
4. 保留稳定的来源位置，必要时另行扩展证据集合；
5. 不向调用方暴露唯一键冲突作为正常去重流程。

## SQLite 约束

在确认所有写入入口已统一后，为新建数据库增加仅针对 `provides` 的唯一索引，例如：

```sql
CREATE UNIQUE INDEX edges_provides_logical_identity
ON edges(from_id, to_id, kind)
WHERE kind = 'provides';
```

实际 SQL 应结合当前 `scope_id`、`workspace_id`、`repo_prefix`、`project_id` 的身份模型确认。若节点 ID
不是全局唯一，必须将实际作用域字段纳入索引，避免不同项目之间误冲突。

数据库约束不能替代写入层合并，因为约束本身无法合并置信度、来源层级和元数据。

## 现有数据库处理

项目当前以可重建数据库为主，不实现旧版本在线迁移。正式启用唯一索引前：

1. 对现有数据库执行重复逻辑边审计；
2. 按 `From + To + Kind` 保留证据最强的一条；
3. 删除重复行；
4. 再创建唯一索引；
5. 更新 schema 版本或明确要求重建数据库。

如果发现无法安全合并的证据字段，必须先定义保留规则，不能直接使用 `DELETE` 清理。

## 测试验收

至少补充以下测试：

- 内存图重复写入不同来源文件、不同位置的 `Provides`，最终只有一条；
- SQLite 图重复写入同一逻辑边，最终只有一条；
- Shadow Load 写入重复 `Provides` 后仍满足唯一性；
- SQLite 唯一索引拒绝绕过统一写入层的重复写入；
- `Origin` 和 `Confidence` 按最强证据合并；
- 不同 `To`、不同 `From` 或不同 `Kind` 的边不能误合并；
- resolver 重复执行、增量索引和跨文件绑定后仍只有一条；
- query-only 派生边仍被禁止持久化。

## 完成标准

- 所有生产写入入口均经过统一逻辑去重；
- SQLite 新数据库具备 `EdgeProvides` 逻辑唯一约束；
- 内存和 SQLite 行为一致；
- 重复边审计和 schema 版本策略明确；
- 相关定向测试及全量可执行测试通过。

