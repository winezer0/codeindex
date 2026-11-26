# Edge.Vias 多生成机制证据实施方案

状态：待独立实施

## 实施前修订

本方案按以下约束实施：

1. `NormalizeVias`、`MergeVias` 和 `CloneVias` 放在 `parser/graphrelations`，作为跨 parser、Memory、SQLite 和 resolver
   的关系合并工具；不放入 `basetypes`，避免基础模型包承担存储合并职责，也避免依赖方向反转。
2. `Vias` 的规范结果由存储层和统一关系写入层保证。调用方传入的 `Edge` 不要求在所有后端中被原地回写；测试应以最终存储结果为准。
3. 所有写入入口必须遵循同一合并规则，不得只覆盖 `AddEdge`/`AddBatch`：包括 `Reindex`、`ReindexEdges`、ShadowBatch、
   `PersistEdgeAttributes` 以及 Memory/SQLite 的 upsert 路径。
4. SQLite schema 从 `via` 切换到 `vias` 后不提供旧数据库迁移。实施前必须删除并重建开发数据库，并通过关闭后重新打开测试确认数据完整性。

## 一、背景

`Edge.Via` 当前使用单个字符串记录边的生成机制。同一逻辑边可能被多个解析器、框架识别器或语义增强器独立发现，例如同时通过 RPC
stub、依赖注入或框架绑定得到。单值 Via 必须在多个有效机制之间选择一个值，会丢失证据，并引入人为的优先级或字典序冲突策略。

本方案将单值 `Via string` 替换为规范化的 `Vias []string`，使 Via 回归“生成机制证据集合”的单一职责。

项目处于开发阶段且数据库会重建，因此不提供历史数据迁移、旧字段读取或双写兼容。

## 二、目标与非目标

### 2.1 目标

1. 完整保留同一逻辑边的全部生成机制。
2. 消除 Via 值之间的胜负选择和写入顺序影响。
3. Memory、SQLite、parser、codeindex、mgsast 和输出 DTO 使用同一多值语义。
4. Vias 不参与边身份、稳定签名和路径身份。
5. 投影分类、遍历方向和权威等级继续由其他专用字段表达。

### 2.2 非目标

1. 不使用 Vias 表达投影边类型。
2. 不使用 Vias 表达正向或反向遍历。
3. 不使用 Vias 表达 Origin、Confidence 或解析结果权威等级。
4. 不支持按旧 `Via` 字段兼容读取历史数据库。
5. 暂不提供按单个 Via 值进行高频数据库索引查询。

## 三、数据模型

### 3.1 Edge 字段

将：

```go
Via string `json:"via,omitempty"`
```

替换为：

```go
Vias []string `json:"vias,omitempty"`
```

不同时保留 `Via` 和 `Vias`，避免双重权威字段。

### 3.2 规范化规则

所有 Vias 在进入去重、持久化和输出边界前必须：

1. 去除空字符串。
2. 去除首尾空白。
3. 去重。
4. 按字典序排序。
5. 空集合统一为 `nil`。

建议在 `parser/graphrelations` 提供：

```go
func NormalizeVias(vias []string) []string
func MergeVias(left, right []string) []string
func CloneVias(vias []string) []string
```

返回值必须是独立切片，禁止与输入共享可变底层数组。`NormalizeVias` 负责规范化单个集合，`MergeVias` 负责并集、去重和排序，
`CloneVias` 负责跨模块、缓存和 DTO 边界的切片隔离；三者都不得修改输入切片。

## 四、职责边界

| 信息          | 唯一权威载体                          |
|-------------|---------------------------------|
| 关系语义        | `Edge.Kind`                     |
| 查询期投影分类     | `IsProjectionEdge(Edge.Kind)`   |
| 投影来源        | `MetaDerivedFrom`               |
| 生成机制证据      | `Edge.Vias`                     |
| 来源权威等级      | `Origin`、`Confidence`           |
| mgsast 遍历方向 | `GraphEdge.TraversalDirection`  |
| 边身份         | `EdgeKey`、`StableEdgeSignature` |

`query-dispatch`、`reverse_entrypoint:*` 等查询或遍历状态禁止写入 Vias。

## 五、去重与合并

### 5.1 parser 去重

重复逻辑边合并时执行：

```go
existing.Vias = MergeVias(existing.Vias, incoming.Vias)
incoming.Vias = append([]string(nil), existing.Vias...)
```

Vias 不参与 `StableEdgeSignature`，不同生成机制仍属于同一逻辑边。

### 5.2 codeindex Memory

同一 `EdgeKey` 冲突时对 Vias 做集合并集。存储层必须保证最终出边观察到规范化结果；是否回写调用方持有的 incoming Edge
不作为跨后端契约。

### 5.3 codeindex SQLite

`edges` 表将：

```sql
via TEXT NOT NULL DEFAULT ''
```

替换为：

```sql
vias TEXT NOT NULL DEFAULT '[]'
```

字段存储规范化 JSON 字符串数组。当前没有按 Via 过滤的高频查询，因此暂不增加 `edge_vias` 关联表和额外 Join。

SQLite 写入前在 Go 中合并并编码规范化 Vias。批量写入、Reindex 和 Shadow 写入必须复用同一合并函数，不在 SQL 中复制集合算法。

若原子 upsert 需要读取已有 Vias，可在写锁和事务内查询当前行、执行 `MergeVias` 后更新；不得依赖 JSON 文本字典序或写入顺序。批量写入应先在
Go 中按完整 EdgeKey 聚合，再执行 SQLite upsert，避免同一批次内因写入顺序产生不同结果。

## 六、属性更新边界

1. AddEdge、AddBatch、Reindex、ReindexEdges 和 ShadowBatch 负责合并 Vias，且必须复用 `graphrelations.MergeVias`。
2. `PersistEdgeAttributesContext` 不得用旧 Edge 快照降低或清空数据库 Vias；属性更新必须读取当前持久化值并执行并集更新。
3. 如果业务需要后置增加机制，提供显式接口：

```go
AddEdgeViasContext(ctx context.Context, edge *basetypes.Edge, vias ...string) error
```

该接口只做集合并集，不提供删除机制。

4. 如未来确需删除错误机制，另行提供语义明确的替换接口，不复用普通属性持久化方法。

## 七、跨模块修改范围

### 7.1 parser

- `basetypes.Edge.Via` 改为 `Vias`。
- Via 常量继续作为单个机制值使用。
- `NodeEmitter`、语言解析器和图关系去重改为切片写入与集合合并。
- 更新 StableEdgeSignature、序列化和单元测试。

### 7.2 codeindex

- Memory 和 SQLite 存储改为多值模型。
- Schema、扫描器、写入语句、属性更新和 Shadow/Reindex 路径统一修改。
- graphquery、resolver、indexer、CLI、工具 DTO 和测试改为输出 `vias`。
- 投影判断继续只依赖 Kind。

### 7.3 mgsast

- `graphprov.GraphEdge.Via` 改为 `Vias`。
- SQLite reader、codeindex query adapter、路径证据和审计输出改为多值。
- 路径指纹继续排除 Vias。

## 八、API 与序列化影响

JSON 输出从：

```json
{"via":"grpc.stub"}
```

改为：

```json
{"vias":["grpc.stub","spring.di"]}
```

项目不保留旧 JSON 字段。调用方、前端和测试夹具必须一次性同步更新。

## 九、实施顺序

1. 在 `graphrelations` 增加 `NormalizeVias`、`MergeVias`、`CloneVias` 及测试，验证交换律、结合律、幂等性和输入切片不被修改。
2. 修改 `Edge` 数据模型和 parser 全部写入点。
3. 修改 Memory 存储并完成 AddEdge、AddBatch、Reindex、ReindexEdges、ShadowBatch 和属性更新的一致性测试。
4. 修改 SQLite schema、codec 和所有写入路径；删除并重建旧数据库，完成关闭/重开测试。
5. 修改 graphquery、resolver、CLI 和公共 DTO。
6. 修改 mgsast GraphEdge、adapter 和证据输出。
7. 清理全部 `.Via`、`"via"` 和旧数据库列引用。
8. 更新 implementation-notes，确认数据库重建要求、输入对象回写契约和跨后端存储结果契约，并执行全量测试。

## 十、测试要求

1. NormalizeVias 覆盖 nil、空值、空白、重复值和排序。
2. MergeVias 覆盖交换律、结合律、幂等性及输入切片不被修改。
3. StableEdgeSignature 不因 Vias 不同而变化。
4. 同一 EdgeKey 的多个机制在 Memory 与 SQLite 中都完整保留。
5. AddEdge、AddBatch、Reindex、ReindexEdges、ShadowBatch 和 `PersistEdgeAttributesContext` 结果一致，且属性更新不会丢失已有
   Vias。
6. SQLite 关闭重开后 Vias 完整保留且顺序稳定。
7. query projection 与 reverse traversal 不写入 Vias。
8. mgsast 路径指纹不因 Vias 不同而变化。
9. JSON 输出只包含 `vias`，不包含旧 `via`。
10. 全仓生产代码不存在 `Meta["via"]` 和单值 `Edge.Via`；所有切片跨边、缓存、DTO 和存储边界均已隔离复制。

## 十一、风险与控制

### 11.1 修改范围较大

这是跨 parser、codeindex 和 mgsast 的模型变更。必须按模块顺序实施，并在每个阶段保持可编译，避免同时进行无关重构。

### 11.2 SQLite 合并性能

在 Go 中读取并合并现有 JSON 会增加重复边写入成本。应优先在进入存储前批量去重；SQLite 行级合并作为跨批次冲突保护。

### 11.3 可变切片共享

Vias 是切片，错误共享底层数组会导致边之间相互污染。所有跨边赋值、返回和存储缓存都必须复制切片，并通过测试验证。

### 11.4 输出体积增加

大多数边预计只有一个机制。使用 `omitempty`，并保持集合去重，避免重复字符串扩大结果。

## 十二、验收标准

- `Edge` 和 `GraphEdge` 不再包含单值 Via 字段。
- Vias 是排序、去重、无空值的生成机制集合。
- Vias 不参与边身份、投影分类、权威等级和路径身份。
- Memory、SQLite、parser、codeindex、mgsast 和 JSON 输出语义一致。
- 所有旧 `via` 字段、数据库列、Meta 兼容代码和裸字符串状态值均已删除。
- 不包含历史数据库迁移或旧 API 兼容代码。
- parser、codeindex、mgsast 全量测试通过。
