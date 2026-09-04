# Via 职责收缩与投影 Kind 归一方案

状态：实施中

## 一、背景

当前图模型已经通过 `basetypes.IsProjectionEdge(edge.Kind)` 统一识别查询期投影边，并在持久化边界拒绝
`EdgeMethodDispatchTo`、`EdgeRouteToHandler` 等投影 Kind。

但现有实现仍使用 `ViaQueryDispatch` 重复标记投影身份，并在 SQLite Via 冲突策略中识别 `query-dispatch` 和
`reverse_entrypoint:*`。mgsast 还把反向入口遍历写入 `GraphEdge.Via`，并让 Via 参与路径指纹。这使 Via
同时承担生成机制、投影分类、遍历方向和路径身份等多种职责。

项目处于开发阶段，数据库会重建，因此本方案不提供历史数据迁移和旧格式兼容。

## 二、目标职责

| 信息          | 唯一权威载体                         |
|-------------|--------------------------------|
| 关系语义        | `Edge.Kind`                    |
| 是否查询期投影     | `IsProjectionEdge(Edge.Kind)`  |
| 投影来源        | `MetaDerivedFrom`              |
| 生成机制        | `Edge.Via`                     |
| 来源权威等级      | `Origin`、`Confidence`          |
| mgsast 遍历方向 | `GraphEdge.TraversalDirection` |
| 边与路径身份      | 结构字段，不包含 Via                   |

`Edge.Via` 只记录稳定的生成机制，例如 `grpc.stub`、`sql.callsite`、`spring.di` 和 `framework.entry`。

## 三、实施方案

### 3.1 投影统一按 Kind 分类

1. 删除 `ViaQueryDispatch`。
2. `MethodDispatchProjector` 只生成 `EdgeMethodDispatchTo` 和 `MetaDerivedFrom`，不再写 Via。
3. 查询统计、投影去重和持久化校验统一调用 `IsProjectionEdge`。
4. 测试不再通过普通 `EdgeCalls + ViaQueryDispatch` 模拟投影边。

### 3.2 反向入口遍历退出 Via

1. 删除 `ViaReverseEntrypointPrefix` 和裸字符串 `reverse_entrypoint:`。
2. mgsast 在 `GraphEdge.TraversalDirection` 中记录反向遍历。
3. 反向边保留原始 Via；遍历方向不覆盖生成机制。

### 3.3 Via 不参与身份

1. `StableEdgeSignature` 继续排除 Via。
2. mgsast 路径指纹移除 Via，改为记录遍历方向。
3. Via 仅作为结果证据输出，不用于制造不同逻辑路径。

### 3.4 简化 Via 冲突策略

查询状态移出 Via 后，内存图和 SQLite 使用同一规则：

1. 非空值优先于空值。
2. 两个非空值冲突时选择字典序较小者，确保与写入顺序无关。
3. 冲突结果只写入 `Edge.Via`，不创建 Meta 冲突字段。

SQLite 使用原子 `ON CONFLICT ... RETURNING via`，当前 incoming Edge 同步数据库最终值。

## 四、测试要求

1. 投影边仅通过 Kind 识别，Via 为空时仍正确统计和去重。
2. 投影边无法进入 Memory 和 SQLite 持久化后端。
3. Via 空值、非空值和两个非空值冲突在 Memory、SQLite 中结果一致。
4. AddEdge、AddBatch、Reindex、ReindexEdges 和 ShadowBatch 使用相同 Via 策略。
5. mgsast 反向入口边保留原始 Via，并记录反向遍历方向。
6. mgsast 路径指纹不因 Via 不同而变化，但遍历方向不同必须可区分。
7. 生产代码不存在 `ViaQueryDispatch`、`ViaReverseEntrypointPrefix`、`reverse_entrypoint:` 和 `Meta["via"]`。

## 五、验收标准

- parser、codeindex、mgsast 相关包测试通过。
- parser 与 codeindex 全量测试通过。
- Memory 与 SQLite 的 Via 选择结果一致。
- 投影分类只依赖 Kind，Via 只表达生成机制。
- 不包含历史数据迁移和旧格式兼容代码。
