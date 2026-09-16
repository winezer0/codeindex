# routemap

## 职责

负责项目级路由快照、Handler/Callable 查找、路由节点与 Contract 事实生成，以及路由元数据合并、去重和图写入。

## 不负责

不解析普通源码，不执行 Resolver，不裁决跨项目调用，也不改变既有路由 Scope 或候选语义。

## API、输入与输出

主要 API 为 `Enrich` 和 `Options`。输入是模块索引、相对文件路径、图写入器、路由模式及项目/Scope 查询函数；输出是路由 Event/Contract 节点和 `emits/provides` 原子边。

## 依赖与数据流

`indexer` 在 Phase 1 解析后直接调用本包；本包依赖外部 `routemap`、`graph_store`、`moduleindex`、`scope` 和 Parser basetypes，不依赖根包。数据流为：模块根 → routemap 提取 → 节点快照查找 → 事实合并去重 → Graph Writer。

## 测试

```text
go test ./indexer/internal/routemap -count=1
```

## 限制

当前实现仅在 Go 模块上运行，并遵循 `RouteMapMode` 的 off/auto/force 规则。动态或低置信度注册保留候选状态；外部提取器失败按既有非阻塞行为记录。
