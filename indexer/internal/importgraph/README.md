# importgraph

## 职责

负责 ImportBinding Fact 的持久化映射、Import Alias/逻辑路径处理、目标 CodeUnit 查找、候选状态更新及导入绑定依赖投影所需的目标信息。

## 不负责

不解析源码，不复制 `enrich/modulelink` 或 `enrich/tsaliaslink` 规则，不做最终 UNRS 裁决，也不执行 Resolver 调度。

## API、输入与输出

主要 API 为 `PersistParserImportBindings`、`PersistImportBindingTargetUnits`、`ImportBindingFacts`、`BindingTargetUnit` 和 `BindingLogicalPath`。输入是 Parser Binding Facts、节点快照、Scope、Alias Cache 和图写入器；输出是规范化绑定、目标 Unit、候选列表和 ResolutionState。

## 依赖与数据流

`indexer` 在 Phase 1～3 直接组装并调用本包；本包依赖 `graph_store`、`enrich/tsaliaslink`、`scope`、`identity` 与 Parser import 工具，不依赖根包。数据流为：Parser Fact → binding normalization/persistence → node snapshot lookup → target binding update。

## 测试

```text
go test ./indexer/internal/importgraph -count=1
```

## 限制

仅在唯一命中时写入 resolved target，多命中保留 ambiguous candidates；外部模块遵循既有 external 状态。Alias 解析依赖现有缓存和语言族规则。
