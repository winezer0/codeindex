# dataflow

## 职责

负责待处理 Dataflow Fact 的有界存储、批处理、内存超限 Spill、Reset、Close、取消处理，以及持久化边拆离和事实整理。

## 不负责

不新增解析状态，不进行候选评分，不决定 Resolver 调度，也不推断数据流类型。

## API、输入与输出

主要 API 为 `NewStore`、`NewStoreWithLimit`、`NewStoreWithLimits`、`Store.Append/Process/Reset/Close`、`AnnotatePendingDataflowProducers` 和 `DetachPreexistingDataflowEdges`。输入是 `basetypes.DataflowFact`、图写入器和 Resolver Processor；输出是待重试事实、处理计数和错误。

## 依赖与数据流

`indexer` 组合 Store，并在 Phase 1/3 直接调用本包；本包实现 `resolver/pipeline.PendingDataflowStore`，依赖 graph store 与 parser basetypes，不依赖 `indexer`。数据流为：Parser Fact → Store（内存/Spill）→ bounded Processor → 保留未解析 Fact 或发布证据。

## 测试

```text
go test ./indexer/internal/dataflow -count=1
```

## 限制

默认内存上限为 8 MiB、Spill 上限为 256 MiB、默认批大小为 512；单条记录最多 16 MiB。Spill 使用临时文件，磁盘故障或取消会保留未处理事实并返回错误。
