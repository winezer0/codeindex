# 持久化节点 ToNode 规范化实施方案

> 状态：计划中
>
> 目标：所有持久化真实节点使用 `ToNode` 生成规范 `NODE::...` ID；未解析目标只保留在边的 `Edge.To` 中，不物化为节点。

## 1. 最终设计

### 1.1 持久化真实节点

写入 Memory、SQLite 或其他图存储的真实 `Node` 必须满足：

```text
Node.ID == CanonicalToNodeID(Node)
```

规范 ID 的身份信息由 `ToNode` 统一编码，至少覆盖：

- `NodeKind`；
- `Name`；
- `FilePath`；
- `StartLine`、`StartCol`；
- `PkgName`；
- `ScopeID`；
- `TypeName`、`Method`；
- `Language`；
- `ArgCount` 等身份字段。

不得再使用以下形式作为持久化节点 ID：

```text
caller
method_run
a.go::Run
pkg::Type::Method
```

### 1.2 未解析目标

未解析调用只能表示为边目标：

```text
Edge.To = UNRS::[...]
```

`UNRS::` 必须是完整规范格式。禁止：

- `UNRS::Ping` 等裸格式；
- 把 `UNRS` 目标写入节点表；
- 为未知符号创建全局虚假节点。

### 1.3 临时对象和查询投影

以下对象不属于持久化真实节点，可以不进入节点 ID 校验：

- 查询阶段的候选边投影；
- 审计模式的临时分支边；
- resolver 尚未提交的中间对象；
- 单元测试中的临时结构。

但是，只要对象进入图存储，就必须执行规范化校验。

## 2. 统一 ID 生成和校验 API

在 `parser/basetypes` 提供统一入口：

```go
func CanonicalNodeID(node *Node) (string, error)
func ValidateCanonicalNode(node *Node) error
```

实现要求：

1. 根据 Node 字段重新构造 `ToNode`；
2. 生成 ID 时清空旧 `ID`，不得复用已有 canonical ID；
3. 真实节点固定使用 `IsResolved=true`，生成 `NODE::...`；
4. 未解析目标继续使用 `ToNode{IsResolved:false}.ToNodeID()`，但不生成 Node；
5. 校验 `Node.ID` 是否等于重新生成的规范 ID；
6. 校验规范 ID 是否能被 `ParseToNode` 完整解析；
7. 校验 ID 内 ScopeID 与 Node.ScopeID 一致；
8. 校验 Node 不能使用 `UNRS::` 前缀。

不能仅通过判断 `NODE::` 前缀完成校验。严格校验必须基于清空 ID 后重新编码的结果。

## 3. 分阶段实施

### P0：建立规范化基础能力

- 在 `parser/basetypes` 增加 `CanonicalNodeID` 和 `ValidateCanonicalNode`；
- 统一处理 `NODE`、`UNRS`、Scope 和字段一致性；
- 补充规范 ID round-trip、字段变化、malformed ID、Scope 冲突和 `UNRS Node` 测试；
- 确认同一 Node 字段始终产生同一 ID。

### P1：迁移 parser 和生产节点生成路径

逐项检查并修改：

- 各语言 parser 的 NodeEmitter；
- 文件、函数、方法、类型、字段、变量节点；
- `Node.InitID`、`Node.NodeID` 及相关 helper；
- parser context 和 scope 注入；
- contract、route、module 节点。

统一流程：

```text
构造完整 Node 字段
    ↓
CanonicalNodeID(node)
    ↓
写入 Node.ID
    ↓
提交图存储
```

禁止手工拼接 `NODE::`、`UNRS::` 或 `pkg::Type::Method` ID。

### P1：迁移 resolver 和 synthetic 节点

检查并修改：

- 标准库函数和方法物化；
- builtin、external call、factory receiver 节点；
- contract、route、dispatch 节点；
- cross-repository、dataflow 和 value-flow 节点；
- incremental staging 和 graph clone 节点。

要求：

- 所有真实 synthetic Node 使用 `CanonicalNodeID`；
- external 节点必须继承合法 caller Scope；
- scoped graph 缺少 caller Scope 时，不写入无 Scope 节点，保留 unresolved/candidate 证据；
- 边目标变更使用 `RetargetEdge`；
- 批量变更使用 `ReindexEdgesContext`。

### P2：存储层强制校验

在 Memory、SQLite 的统一写入口执行：

```go
ValidateCanonicalNode(node)
```

校验规则：

| 情况 | 处理 |
|---|---|
| 规范 `NODE` ID 且字段一致 | 接受 |
| `NODE` ID 解析失败 | 拒绝 |
| ID 与 Node 字段不一致 | 拒绝 |
| `UNRS` Node | 拒绝 |
| scoped graph 中 ScopeID 缺失 | 拒绝 |
| ID Scope 与 Node Scope 不一致 | 拒绝 |
| 普通 opaque ID | 拒绝 |

Memory 和 SQLite 必须保持相同校验语义。

### P2：清理测试和内部 fixture

将测试中的：

```go
&basetypes.Node{ID: "caller"}
```

统一改为测试辅助函数，由辅助函数自动生成规范 ID：

```go
func testNode(kind basetypes.NodeKind, name, file string) *basetypes.Node
```

重点清理 `graph_memory`、`graph_sqlite`、`graphquery`、`resolver`、`testdata-indexer` 和 benchmark fixture。

### P3：边和索引一致性验证

节点规范化后，检查所有边：

- `Edge.From` 必须指向真实规范 Node；
- 已确认目标 `Edge.To` 必须指向真实规范 Node；
- 未解析目标 `Edge.To` 必须是完整 `UNRS`；
- 候选目标只能保存在 `MetaCandidateEvidence`；
- resolver retarget 后必须原子更新边索引；
- 增量删除和重建不能留下旧节点 ID 或孤立 synthetic 节点。

## 4. 旧数据处理策略

不执行历史数据迁移、自动回填或兼容解析。

发现旧格式数据时：

```text
打开/写入检测到不兼容数据
    ↓
返回 rebuild required
    ↓
删除并重新索引生成新图
```

旧数据库中的 opaque ID、旧格式 ID 和裸 `UNRS` 不转换为新 ID。

## 5. 风险和处理方式

### 5.1 改动范围较大

现有测试和部分内部 fixture 使用 opaque ID，需要集中替换测试 helper，不能在存储层继续保留兼容分支。

### 5.2 节点字段变化会导致 ID 变化

补充 Scope、Package、Type 或 ArgCount 后，节点 ID 可能变化。相关边必须使用：

```text
RetargetEdge
+ ReindexEdgesContext
```

不能直接修改 `Edge.To` 后绕过索引更新。

### 5.3 未知节点不能伪装成真实节点

未知符号仍通过 unresolved 边和候选证据参与审计传播，不能为了满足节点 ID 规范而创建虚假 `Node`。

## 6. 测试验收清单

必须覆盖：

- 所有 Node ID 都由 ToNode 生成；
- Node 字段与 ID 双向 round-trip；
- malformed `NODE` 和 `UNRS` 被拒绝；
- `UNRS` 不会写入节点表；
- opaque Node ID 被拒绝；
- Scope 不一致被拒绝；
- Memory 和 SQLite 行为一致；
- 标准库 external 节点正确继承 Scope；
- 缺少 Scope 时保留 unresolved/candidate 边；
- retarget 后索引保持一致；
- 增量删除不会留下旧节点和旧边；
- candidate evidence 不被误写成 Node；
- 全量 `go test ./...`、`go vet ./...` 和 `go test -race ./...` 通过。

## 7. 最终完成标准

只有同时满足以下条件，才能启用存储层的全量硬校验：

1. parser 和 resolver 的生产节点生成路径全部完成迁移；
2. Memory、SQLite 和 staging 写入口全部接入规范校验；
3. 测试 fixture 不再依赖 opaque Node ID；
4. `UNRS` 只存在于未解析边，不存在于 Node 表；
5. 旧数据库明确要求重建，不再执行历史兼容；
6. 全量测试、静态检查和 race 测试通过。

最终规则：

> 持久化真实节点必须由 ToNode 生成规范 NODE ID；未解析关系保留为规范 UNRS 边；证据不足通过 Origin 和候选证据降级，而不是创建不规范或虚假的节点。
