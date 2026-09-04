# Edge.ConfidenceLabel 移除实施方案

状态：已实施

日期：2026-08-21

## 1. 背景

当前 `Edge` 同时保存：

- `Confidence`：数值型置信度；
- `ConfidenceLabel`：`EXTRACTED`、`INFERRED`、`AMBIGUOUS` 等展示标签。

`ConfidenceLabel` 实际上主要由 `Edge.Kind` 和 `Confidence` 推导得到，但目前又被写入：

- `parser/basetypes.Edge`；
- SQLite `edges.confidence_label` 列；
- `mgsast/graphprov.GraphEdge`；
- 语义增强和投影边生成逻辑；
- 部分合并、复制和审计逻辑。

这造成了两个问题：

1. `Confidence` 变化后，标签可能没有同步更新；
2. 数值和标签形成两个可持久化事实，增加了结构、存储和跨模块同步成本。

## 2. 目标

### 2.1 目标

1. `Edge.Confidence` 成为唯一的置信度权威字段。
2. 移除 `Edge.ConfidenceLabel` 结构体字段。
3. 移除 SQLite `edges.confidence_label` 存储列及相关读写逻辑。
4. 移除 mgsast 图传输模型中的存储型 `ConfidenceLabel` 字段。
5. 所有展示标签统一通过一个纯函数按 `Kind + Confidence` 即时计算。
6. 合并、复制、持久化和身份计算不再处理置信度标签。

### 2.2 非目标

- 不改变 `Confidence` 的数值范围和现有评分规则。
- 不把 `ConfidenceLabel` 搬到 `Edge.Meta`。
- 不为历史数据库增加兼容读取或迁移逻辑；开发阶段数据库统一重建。
- 不立即删除对外 JSON 中的 `confidence_label` 展示字段；如仍有消费者需要，可由输出层即时派生。

## 3. 目标数据模型

```text
Edge.Kind + Edge.Confidence
            │
            ▼
ConfidenceLabelFor(kind, confidence)
            │
            ├── CLI/API 展示标签（可选）
            └── mgsast/audit 展示或规则判断
```

约束如下：

- `Confidence` 是唯一写入和持久化的置信度事实；
- `ConfidenceLabelFor` 必须是无副作用、确定性的纯函数；
- 任何模块不得接收或写回一个独立的置信度标签作为权威输入；
- 标签只能在展示、审计或规则计算边界生成；
- 标签不参与 Edge 身份、去重和冲突合并。

## 4. 现状审计与处理结论

| 位置                             | 当前问题                  | 处理方式                                          |
|--------------------------------|-----------------------|-----------------------------------------------|
| `parser/basetypes.Edge`        | 保存可推导字段               | 删除 `ConfidenceLabel`                          |
| `basetypes.ConfidenceLabelFor` | 已有统一推导函数              | 保留并作为唯一实现                                     |
| `semantic/tstypes`             | 存在重复的本地推导函数           | 删除本地实现，调用 basetypes 函数                        |
| `parser/basetypes.edge_dedup`  | 合并时复制标签               | 删除标签合并逻辑                                      |
| `parser/graphrelations`        | 持久化边合并时复制标签           | 删除标签合并逻辑                                      |
| SQLite schema                  | 保存 `confidence_label` | 删除列、参数和扫描项                                    |
| graph memory                   | 主要保存对象引用              | 删除相关复制/合并代码                                   |
| graph query projection         | 创建标签字段                | 只设置 `Confidence`，展示时派生                        |
| semantic providers             | 同时写入数值和标签             | 只写入 `Confidence`                              |
| `mgsast.GraphEdge`             | 跨模块复制标签               | 删除传输字段，按需派生                                   |
| CLI/API 输出                     | 直接读取标签                | 改为 `ConfidenceLabelFor(e.Kind, e.Confidence)` |
| auditflow                      | 使用标签参与规则降级            | 改为只接收数值，或在边界派生                                |

## 5. 实施步骤

### 阶段一：统一标签推导逻辑

1. 保留 `parser/basetypes/ConfidenceLabelFor`。
2. 对照 `semantic/tstypes.confidenceLabelFor` 建立完整表驱动测试。
3. 确认以下边界行为保持不变：
    - 结构性关系的固定 `EXTRACTED` 规则；
    - `confidence >= 0.9`；
    - `0.5 <= confidence < 0.9`；
    - `0 < confidence < 0.5`；
    - `confidence <= 0`。
4. 删除 `semantic/tstypes` 的重复实现，统一调用 basetypes 函数。

### 阶段二：删除领域模型字段

1. 从 `parser/basetypes.Edge` 删除 `ConfidenceLabel`。
2. 删除所有结构体字面量中的 `ConfidenceLabel:`。
3. 删除所有 `edge.ConfidenceLabel` 读取和赋值。
4. 删除 Edge 去重和持久化边合并中的标签复制逻辑。
5. 检查 `StableEdgeSignature`、`EdgeKey`、哈希和排序逻辑，确保没有重新引入标签。

### 阶段三：删除 SQLite 存储字段

1. 从 `edges` 表删除 `confidence_label` 列。
2. 从 `lookupEdgeCols`、`scanEdge`、Insert/Update SQL 中删除对应参数。
3. 调整所有 SQL 占位符数量和扫描顺序。
4. 删除旧 schema 兼容分支和标签回填逻辑。
5. 提升当前 schema/contract 版本，使旧数据库直接要求重建。
6. 更新 SQLite 存储测试，验证 `Confidence` 可以完整 round-trip，且数据库不再保存标签。

数据库策略：不编写历史数据迁移。数据库重建后只生成新结构。

### 阶段四：清理生产者和消费者

生产者只保留数值字段：

- semantic enrich、SCIP、Go analysis；
- route/method dispatch projection；
- resolver speculative edge；
- parser graphrelations；
- mgsast codeindex reader。

消费者按边界处理：

- CLI/API：需要展示时调用 `ConfidenceLabelFor`；
- mgsast audit：规则输入优先使用 `Confidence`，不读取标签；
- graph query：返回边对象时不携带存储型标签；
- 任何 DTO 若保留 `confidence_label`，必须明确标记为派生展示字段，不得回写图存储。

### 阶段五：清理 mgsast 传输模型

1. 从 `mgsast/graphprov.GraphEdge` 删除 `ConfidenceLabel`。
2. 更新 SQLite reader 和 codeindex query 转换逻辑。
3. 更新 auditflow、Web UI 和 API 映射逻辑。
4. 需要展示时在 DTO 组装层调用统一推导函数。

## 6. 测试方案

### 6.1 basetypes

- `ConfidenceLabelFor` 全边界表驱动测试；
- 所有已知 `EdgeKind` 的标签结果稳定测试；
- `Confidence` 变化后重新计算标签的测试；
- Edge 去重后只保留数值，不存在标签合并行为；
- 编译级搜索确认 `Edge.ConfidenceLabel` 不再存在。

### 6.2 SQLite

- 新建数据库 schema 成功；
- Edge 的 `Confidence` 写入、读取一致；
- AddEdge、AddBatch、Reindex、PersistEdgeAttributes 全部覆盖；
- schema 中不存在 `confidence_label`；
- 旧 schema 被拒绝并提示重建。

### 6.3 semantic/codeindex/mgsast

- semantic provider 只更新 `Confidence`；
- projection edge 的标签由 `Kind + Confidence` 得到；
- mgsast reader 不复制标签字段；
- auditflow 在没有标签字段时结果不变；
- CLI/API 的派生标签与迁移前规则一致。

### 6.4 全局静态检查

```text
ConfidenceLabel
confidence_label
\.ConfidenceLabel
```

生产代码中只允许出现：

- 统一推导函数；
- 测试中的期望值；
- 明确的展示层派生字段（如果仍保留外部输出）。

## 7. 风险与控制

### 风险一：标签规则分叉

处理：先合并 basetypes 与 semantic/tstypes 的规则，并建立同一组表驱动测试，再删除字段。

### 风险二：外部消费者依赖 `confidence_label`

处理：内部模型和数据库先删除存储字段；对外输出如有需要继续保留同名字段，但由输出层即时计算，禁止反向写入。

### 风险三：零值 Confidence 的语义变化

处理：保持当前零值处理规则，不在本任务中修改默认置信度；重点验证 `confidence <= 0` 的标签结果。

### 风险四：SQLite 参数顺序错位

处理：同步维护 schema、lookup 列表、Insert 参数、Update 参数和 scan 顺序，并运行存储层全量测试。

## 8. 验收标准

1. `basetypes.Edge` 不再包含 `ConfidenceLabel`。
2. SQLite `edges` 表不再包含 `confidence_label`。
3. mgsast 持久化/传输模型不再保存标签字段。
4. 生产代码不存在标签赋值、标签合并和标签持久化逻辑。
5. 所有展示标签均由统一函数即时派生。
6. `Confidence` 更新后不会产生旧标签残留。
7. Parser、Codeindex、Mgsast 相关测试通过。
8. 不保留旧数据库兼容代码，数据库可直接重建。

## 9. 推荐实施顺序

```text
统一推导函数和测试
        ↓
删除 Edge 字段及所有生产者赋值
        ↓
删除 SQLite 列和读写参数
        ↓
清理 semantic/codeindex/mgsast DTO
        ↓
恢复展示层的即时派生
        ↓
全量测试与静态搜索
```
