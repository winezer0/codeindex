# shadow

## 职责

负责 Shadow Graph 的 Repository Projection、批量发布参数、Memory/SQLite BulkLoad 边界和原子发布所需的批处理策略。

## 不负责

不执行 Parser/Resolver，不决定增量失效集合，不重新定义 Scope 规则，也不保存第二套图谱事实。

## API、输入与输出

主要 API 为 `RepositoryProjection`、`MaxFileCount`、`DrainBatch` 和 `FlushBatch`。输入是内存图、仓库身份、Mutation Writer 和批次数据；输出是仓库投影图、写入批次或错误。

## 依赖与数据流

`indexer` 在冷启动、增量和发布流程中调用本包；本包依赖 `graph_memory`、`graph_store`、`scope` 和 Parser basetypes，不依赖根包。数据流为：Shadow Graph → Repository Projection/批量 Drain → SQLite 或 Memory 原子发布。

## 测试

```text
go test ./indexer/internal/shadow -count=1
```

## 限制

默认 shadow 文件阈值为 500000，默认 drain 批量为 100000，环境变量只允许既有范围内覆盖。发布失败必须由调用方执行恢复；本包不改变后端事务语义。
