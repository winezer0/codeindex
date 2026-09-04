# subgraph

`subgraph` 提供基于 `graph_store.ContextQueryReader` 的有界子图遍历。它从一个起点展开邻接节点，返回遍历范围内的节点集合、边集合、最大到达深度以及是否因预算而截断。

本包是子图方向、统一预算和截断语义的唯一实现。后端负责实现只读接口，业务适配层负责把 `basetypes` 转换为自身 DTO。

## 主要用途

`subgraph` 用于回答“这个节点附近有什么”，适合在不加载完整代码图的情况下提取一块大小可控的分析上下文。典型用途包括：

- 获取函数或方法的上下游调用邻域。
- 收集风险节点附近的数据流、控制流和调用关系。
- 为安全规则、AI 分析和人工审计提供有限上下文。
- 为 WebUI 构造局部关系图。
- 在完整路径缺失时收集附近节点和边作为诊断证据。

`Budget.MaxDepth` 限制扩展层数，`Budget.MaxNodes` 限制返回节点规模，`Budget.MaxEdges` 限制总边数，`Budget.MaxFanout` 限制单节点邻边数。调用方必须检查 `Truncation`，因为被预算截断的结果只表示已发现的局部图，不能证明范围之外不存在其他关系。

## 与 graphquery 路径搜索的差异

`subgraph.TraverseContext` 和 `graphquery.QueryEngine.QueryContext` 都会读取图边，但解决的问题不同，不能互相替代。

选择依据可以概括为：

- 需要知道“起点附近有哪些节点和关系”时使用 `subgraph.TraverseContext`。
- 需要判断“source 能否沿有向关系到达 target”或返回具体路径时使用 `graphquery.QueryEngine.QueryContext`。

| 对比项 | subgraph 遍历 | graphquery 路径搜索 |
| --- | --- | --- |
| 目标 | 提取起点周围的有界子图 | 查找 source 到 target 的有向路径 |
| 输入 | 一个 `StartID` | 多个 `Starts` 和可选 `Targets` |
| 输出 | `Nodes`、`Edges`、`Depth`、`Truncated` | 有序路径、Gap、诊断和查询统计 |
| 去重单位 | 节点和边 | 路径状态及端点组合 |
| 主要预算 | `Budget` 中的深度、节点、边和扇出限制 | `Budget` 中的状态数、路径数和路径深度 |
| 双向含义 | 同时读取当前节点的入边和出边 | 从 source 和 target 建立两个前沿并寻找交点 |

两者可以共享 `GraphView`、邻边读取、投影和置信度过滤，但必须保留各自的搜索算法与结果契约。

## 遍历方向

`TraversalDirection` 控制每个已访问节点使用哪一侧邻边：

- `DirectionForward`：沿 `From -> To` 读取出边。
- `DirectionBackward`：沿 `To -> From` 读取入边。
- `DirectionBoth`：对每个节点同时读取入边和出边，相当于按无向邻接关系展开子图。

`DirectionBoth` 不等于 `graphquery.DirectionBidirectional`。前者只需要一个起点，并允许沿任意相邻边连续移动；后者需要 source 和 target，从两端分别进行正向、反向搜索，最终只构造符合边方向的 source-to-target 路径。

例如图中存在 `A -> B <- C` 时，从 `A` 执行 `DirectionBoth` 可以遍历到 `C`，但这不表示存在 `A -> C` 的有向路径，路径搜索不应返回该路径。

## 投影与持久化

默认使用 `ProjectionNone`，只读取持久化边。调用方可显式使用 `ProjectionStandard`，将 `graphquery` 的标准查询投影纳入本次遍历。

投影边只存在于查询结果，不写回 Memory 或 SQLite 图存储；无论是否启用投影，子图遍历都不会修改数据库。
