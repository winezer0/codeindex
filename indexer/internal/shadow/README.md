# shadow

## 职责

负责 Shadow Graph 的 Repository Projection、批量发布参数、Memory/SQLite BulkLoad 边界和原子发布所需的批处理策略。

## 不负责

不执行 Parser/Resolver，不决定增量失效集合，不重新定义 Scope 规则，也不保存第二套图谱事实。

## API、输入与输出

主要 API 为 `Manager.Swap`、`Manager.Drain`、`Manager.PublishGraph`、`RepositoryProjection`、`MaxFileCount` 和 `DrainBatch`。输入是内存图、仓库身份与批次数据；输出是仓库投影图或原子发布结果。

## 依赖与数据流

`indexer` 在冷启动、增量和发布流程中调用本包；本包依赖 `graph_memory`、`graph_store`、`scope` 和 Parser basetypes，不依赖根包。数据流为：Shadow Graph → Repository Projection/批量 Drain → SQLite 或 Memory 原子发布。

## 测试

```text
go test ./indexer/internal/shadow -count=1
```

## 限制

默认 shadow 文件阈值为 500000，默认 drain 批量为 100000，环境变量只允许既有范围内覆盖。发布失败必须由调用方执行恢复；本包不改变后端事务语义。

持久化发布前统一检查 scoped load、rollbackable batch、binding、sidecar 与 metadata 能力。节点和边逐条克隆后分批写入，失败时保留源图，仅提交成功后释放源存储。旧破坏性 Drain 和普通批次、绑定写入回退已删除。

`SwapResult` 是根 Indexer 与本包共享的唯一交换结果；后端接口只在本包内部组合。`swap.go` 决定交换与仓库投影，`publication.go` 集中管理元数据准备和事务生命周期，`graph_batches.go` 负责节点、边的规范化与分批写入。

持久化发布必须提供 `BuildMetadata`，在仓库投影完成后、开启事务前构建元数据。`Drain` 的文件列表是完整文件账本，nil 与空切片均表示空账本；图、绑定、文件时间、索引状态与 sidecar 一起提交。根 Indexer 负责恢复图与 resolver，包内不再保留重复恢复入口。
