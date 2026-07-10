# 适配 TODO List — `query/`

## 1. `query/walk.go`

**位置**: 内部使用 `graph_store.Store` 接口进行遍历，不直接操作 ID 格式字符串。

**状态**: ✅ 无需修改。

但需验证：
- [ ] `WalkBudgeted` 中对边的 `e.To` 字段的读取是否依赖特定格式——不依赖，只做节点存在性检查
- [ ] `GetNode(id)` 查询——id 从边的 From/To 字段来（已封装在 basetypes 中）

**优先级**: 低

---

## 2. `query/engine.go`

**位置**: 查询引擎入口，使用 `graph_store.Store` / `graph_store.Reader` 接口。

**状态**: ✅ 无需修改。

---

## 3. `query/subgraph.go`

**位置**: 子图数据类型，不涉及格式。

**状态**: ✅ 无需修改。

---

## 4. 测试文件

### `walk_test.go`

**位置**: 第14-17行，手动构造 4 个 `ToNode{...}` 测试变量

**状态**: ✅ 已使用 `IsResolved` 和 `NodeKind` 字段，可以兼容新格式。

**需要修改**:
- [ ] 确认测试中使用的边 ID 格式与生产代码一致——若生产代码使用新格式，测试也需同步

**优先级**: 低