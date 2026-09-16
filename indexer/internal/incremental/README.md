# incremental

## 职责

负责增量索引的路径规范化基础能力，并承载失效文件、依赖扩展、重解析和 Snapshot 发布流程所依赖的增量边界。

## 不负责

不新增解析状态，不把增量请求升级为全量扫描，不负责 Parser 语法规则或候选评价。

## API、输入与输出

主要 API 为 `NormalizeInvalidationPaths`；输入是仓库根目录和变更文件集合，输出是去重、排序且 repository-relative 的路径。增量生命周期由根包组合图、Parser、Resolver 和 Snapshot API。

## 依赖与数据流

本包依赖 `scope` 路径契约；根包在失效和重解析流程中直接调用，不反向依赖根包。数据流为：变更路径 → 规范化 → 依赖扩展 → 受影响文件重解析 → Snapshot 合并/发布。

## 测试

其他 API：`ListScopes`、`PackageNodes` 和 `UnitFiles`，分别用于 Scope 快照选择、包节点查询和 CodeUnit 文件映射。

```text
go test ./indexer/internal/incremental -count=1
```

## 限制

路径规范化保持现有 repository-relative 语义；完整增量操作仍受后端 Scope、绑定快照和原子发布能力限制，不保证无外部工具时完成 semantic 增强。
