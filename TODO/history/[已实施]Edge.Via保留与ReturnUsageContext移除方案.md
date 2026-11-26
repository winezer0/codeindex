# Edge.Via 保留与 ReturnUsage/Context 顶层字段移除方案

## 1. 决策

保留 `basetypes.Edge.Via`，将其作为边生成机制的唯一权威字段；仅移除 `Edge.ReturnUsage` 和 `Edge.Context` 两个顶层派生字段。

本方案不删除以下能力：

- `Meta[basetypes.MetaReturnUsage]` 返回值使用语义；
- `RefContextOf` 查询阶段的引用上下文分类；
- 查询 DTO、MCP 和 CLI 按需输出 `return_usage`、`context` 的能力。

`Via`、`Origin`、`MetaReturnUsage` 和查询时 `Context` 的职责必须保持区分：

| 字段                | 职责                                  | 是否持久化到 Edge             |
|-------------------|-------------------------------------|-------------------------|
| `Via`             | 框架、规则或合成机制，例如 gRPC、Temporal、MyBatis | 是，SQLite 使用 `edges.via` |
| `Origin`          | 解析来源和可信层级                           | 是                       |
| `MetaReturnUsage` | 调用返回值的使用方式                          | 是，作为边 Meta              |
| `Context`         | 引用查询时的角色分类                          | 否，仅查询结果投影               |

普通 AST 结构边没有特殊生成机制时，`Via` 允许为空；禁止为了提高覆盖率而统一填充 `ast`。

## 2. 当前问题

### 2.1 Via 丢失

- `parser/basetypes/edge_dedup.go` 的重复边合并只合并 `Origin` 和 `Confidence`，没有合并 `Via`。
- 内存图重复写入会直接替换边对象，可能用没有 `Via` 的边覆盖已有 `Via` 的边。
- `cmd/codeindex` 的 JSON 边输出未暴露 `Via`，导致已保存的 Via 对 CLI 使用者不可见。
- 部分生成器仍使用散落的字符串，而不是 `basetypes.Via*` 常量。

### 2.2 ReturnUsage 和 Context 重复建模

- `Edge.ReturnUsage` 是 `Meta[MetaReturnUsage]` 的顶层镜像，存在双份状态。
- `Edge.Context` 是 `find_usages` 等查询阶段推导出的临时分类，不是边事实，也不应回写或参与持久化。
- 顶层字段会被误认为边的身份属性，增加去重、存储和输出链路的维护成本。

## 3. 实施阶段

### P0：修复 Via 数据保留

1. 扩展重复边合并规则：
    - 旧边为空、新边非空时采用新边的 `Via`；
    - 旧边非空、新边为空时保留旧边的 `Via`；
    - 两者非空且不一致时按明确优先级选择，不在 `Meta` 中记录冲突信息。
2. 内存图重复写入使用同一合并规则，禁止无条件覆盖非空 `Via`。
3. CLI `edgeOutput` 增加 `via` 字段，并从 `e.Via` 输出。
4. 查询投影统一由 `Edge.Kind` 分类，反向入口点由扫描遍历方向表达；二者均不再写入 Via。

### P1：统一 Via 生成入口

1. 为 `tsemitter.EdgeSpec` 增加 `Via` 字段，使语言解析器能够在结构化边描述中直接声明生成机制。
2. `NodeEmitter.Edge`、`PrepareEdge` 和边写入边界统一执行 Via 规范化。
3. 新代码只能写入 `Edge.Via`，禁止写入 `edge.Meta["via"]`。
4. 已完成源代码从 `Meta["via"]` 到 `Edge.Via` 的一次性迁移；运行时代码不再读取、转换或兼容旧 Meta 格式。
5. 不得把泛化的 `MetaProvenance` 自动转换成 `Via`，除非调用方明确确认其值属于 Via 注册表。

### P1：移除 Edge.ReturnUsage 和 Edge.Context

1. 删除 `basetypes.Edge.ReturnUsage` 和 `basetypes.Edge.Context` 字段。
2. 保留 `MetaReturnUsage` 及其读取 helper；所有生产代码统一从 `e.MetaReturnUsage()` 获取返回值使用方式。
3. `Context` 改为查询阶段局部变量或查询结果 DTO 字段，不写入 `basetypes.Edge`，不进入 SQLite `edges` 表，也不参与边身份和去重。
4. CLI、tools/query、MCP 和 dataflow 输出如果需要这些字段，应在 DTO 投影阶段读取或计算：
    - `return_usage` 从 `MetaReturnUsage` 投影；
    - `context` 从当前查询条件或 `RefContextOf` 计算。
5. 删除所有对 `e.ReturnUsage`、`e.Context` 的直接读写和结构体初始化字段。

### P2：覆盖率与一致性验证

新增或补充以下测试：

- 普通 AST 边 `Via` 为空是合法结果；
- 已知框架和合成场景必须写入对应 `Via`；
- 重复边写入顺序互换时，非空 `Via` 不丢失；
- 内存图和 SQLite 的 Via round-trip 一致；
- CLI JSON 能输出 Via；
- `MetaReturnUsage` 能正常投影为 `return_usage`；
- 查询上下文只出现在 DTO，不污染边对象和持久化数据；
- `Via`、`MetaReturnUsage`、查询 `Context` 均不参与边身份和去重签名。

## 4. 验收标准

- 新生产代码不存在 `edge.Meta["via"]` 写入。
- `Edge.Via`、SQLite `edges.via`、查询 DTO 和 CLI 输出保持一致。
- 重复边合并不会清除已有的非空 Via。
- `Edge` 不再包含 `ReturnUsage` 和 `Context` 顶层字段。
- `MetaReturnUsage` 和 `RefContextOf` 相关能力继续可用。
- 普通结构边不会被强制填充无语义的 Via 值。

## 5. 文档关系

本方案 supersede 旧的“移除 Edge.Via 属性实施方案”。旧方案中删除 `Edge.Via`、`edges.via`、Via 查询 DTO 的步骤不再执行。
