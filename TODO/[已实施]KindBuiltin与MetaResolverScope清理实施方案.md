# KindBuiltin 与 MetaResolverScope 清理实施方案

> 实施状态：已完成代码迁移、builtin 分类统一、通配符匹配和定向测试；全量测试仍需在合并后的统一 workspace 中复核。

## 目标

将节点的语义类型与“是否来自内置/标准库”解耦：

- 内置函数使用 `KindFunction`；
- 内置方法使用 `KindMethod`；
- 内置类型使用 `KindType`；
- 内置常量使用 `KindConstant`；
- 使用 `MetaBuiltin=true` 标记内置/标准库来源。

同时评估并移除当前仅用于解析生命周期标记的 `MetaResolverScope`。

## 实施范围

### 1. 移除 `KindBuiltin`

1. 在 `langmeta/builtin` 中直接使用 `basetypes.NodeKind` 作为注册表分类，避免重复定义 `BuiltinKind`。
2. 修改 `MakeToNode`、`MakeToNodeID`、`LookupAndMakeToNode`，不再生成 `KindBuiltin`。
3. 确保 parser-owned 和 resolver 物化节点使用精确节点类型，并写入 `MetaBuiltin`。
4. 删除 `KindBuiltin` 在语义约束、节点合法性判断、过滤器、查询和测试中的引用。
5. 支持精确符号和 `*.Method` 通配符符号查找；receiver 方法统一物化为 `KindMethod`。

### 2. 清理 `MetaResolverScope`

1. 内置节点只保留 `MetaBuiltin`，不再写入 `ResolverScopeBuiltin`。
2. 未解析边使用 unresolved ID、节点类型和 `edgeNeedsResolver` 判断是否进入 resolver。
3. 不再写入或清理 `ResolverScopeCodeIndex`。
4. 保留 `MetaResolverReason`，继续记录跨文件、动态目标和歧义原因。
5. 删除 `MetaResolverScope`、`ResolverScopeBuiltin`、`ResolverScopeCodeIndex` 及对应测试。

## 验收标准

- builtin function/method/type/constant 均使用精确 `NodeKind`；
- 内置节点包含 `MetaBuiltin=true`；
- 普通 unresolved 边仍可由 codeindex resolver 解析；
- 低价值内置调用过滤行为不变；
- parser、resolver、entrypoints、memory、SQLite 相关测试通过；
- 全仓库搜索不到 `KindBuiltin` 和 `MetaResolverScope` 的生产代码引用。

## 数据兼容性

删除 `KindBuiltin` 会改变包含该类型的节点 ID，已有数据库需要完整重新索引。删除 `MetaResolverScope` 不改变节点 ID。

## 实施顺序

先完成 `KindBuiltin` 类型迁移并通过定向测试，再清理 `MetaResolverScope`，最后运行 parser 与 codeindex 的相关全量测试。
