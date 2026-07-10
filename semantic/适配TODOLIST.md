# 适配 TODO List — `semantic/`

## 1. `semantic/scip/enrich_utils.go`

**位置**: 第290, 293, 307, 313, 314-316, 332, 342, 344, 373, 376-377, 383-384行

**当前问题**:

| 行号 | 当前代码 | 说明 |
|------|----------|------|
| 290 | `strings.HasPrefix(nodeID, "ext::")` | 旧格式外部前缀 |
| 293, 332 | `strings.HasPrefix(nodeID, "UNRS::")` | 硬编码字符串 |
| 307, 313, 376-377 | `strings.TrimPrefix(nodeID, "UNRS::")` | 硬编码字符串 |
| 314 | `strings.TrimPrefix(nodeID, "UNRS::")` | 会在新格式下截断错误内容 |
| 315 | `strings.TrimPrefix(nodeID, "main.go::")` | 旧格式文件前缀 |
| 316 | `strings.TrimPrefix(nodeID, "module::")` | 旧格式模块前缀 |
| 342, 344 | `case strings.HasPrefix(nodeID, "module::"):` | 旧格式 |
| 373 | `strings.HasPrefix(nodeID, "module::")` | 旧格式 |
| 383 | `strings.HasPrefix(nodeID, "UNRS::extern::")` | 旧格式混合 |

**需要修改**:
- [ ] `"ext::"` → `basetypes.IsExternalOrigin(nodeID)`
- [ ] `"UNRS::"` → `repoutils.IsUnresolvedTarget(nodeID)` 作为判断
- [ ] `TrimPrefix(e.To, "UNRS::")` → `repoutils.UnresolvedName(e.To)`
- [ ] `"main.go::"` → 新格式下应该从 `nodeID` 解析 `FilePath` 字段
- [ ] `"module::"` → `ParseUnifiedNodeID(nodeID).NodeKind == basetypes.KindModule`
- [ ] `"UNRS::extern::"` → `ParseUnifiedNodeID(nodeID).NodeKind == basetypes.KindFunction && tn.Origin != ""`

**优先级**: 高（SCIP 语义增强，影响所有 SCIP 索引仓库）

---

## 2. `semantic/tstypes/edge.go`

**位置**: 第95行

**当前代码**:
```go
for _, p := range []string{"ext::", "std::", "dep::"} {
```

**问题**: 使用旧格式前缀列表做匹配。

**需要修改**:
- [ ] 改为使用 `basetypes.IsExternalOrigin(id)` 统一判断
- [ ] 或检查 `ParseUnifiedNodeID(id).Origin` 是否在 `[OriginStd, OriginExt, OriginDep]` 中

**优先级**: 高

---

## 3. `semantic/goanalysis/`

### `externals_node.go`

**位置**: 第13, 24, 65行

**当前问题**:
- 第13行：`externalNodeID()` 使用 `fmt.Sprintf("ext::go:%s::%s.%s", ...)` 构造旧格式 ID
- 第24行：`fmt.Sprintf("ext::go:%s::%s", importPath, obj.Name())` 旧格式
- 第65行：`return "ext::" + importPath` 直接字符串拼接

**这是最关键的修改点之一**——goanalysis 使用旧 `ext::` 格式构造**标准库/外部模块节点**的 ID。

**需要修改**:
- [ ] `externalNodeID()` 改为使用 `MakeToNodeMODULE("go", name, importPath, version).EncodeToNode()` 或手动构造 ToNode
- [ ] `ext::go:` 前缀 → `UNRS::[module]::[go:...]::[]::[0]::[0]::[Language:go]::[Origin:ext]`
- [ ] 或用 `ToNode{KindBuiltin/Module, ...}.EncodeToNode()` 生成统一格式 ID

**优先级**: ❗️关键（Go 语义增强，影响所有 Go 仓库）

### `externals_stub.go`

**位置**: 第97行

**当前代码**: `strings.HasPrefix(to, "ext::")`

**需要修改**:
- [ ] 改为 `basetypes.IsExternalOrigin(to)`
- [ ] 第126行：✅ 已使用 `MakeToNodeBASE`，无需修改

**优先级**: 高

### `externals_test.go` / `externals_node_test.go`

**位置**: 测试文件

**状态**:
- `externals_test.go:382`：✅ 已使用新格式 `"NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]"`
- `externals_node_test.go:16-18`：测试数据需确认格式

**需要修改**:
- [ ] 确认 `externals_node_test.go` 中测试数据是否仍需要更新

**优先级**: 中

---

## 4. `semantic/lspprovider/`

**位置**: `provider_hardening_test.go`, `provider_hardening_enrich_test.go`

**问题**: 使用 `fmt.Sprintf("main.go::F%d", i)` 和 `fmt.Sprintf("main.go::%s", name)` 等旧式拼接 ID。

**需要修改**:
- [ ] 测试数据迁移为新格式

**优先级**: 低（测试数据）

---

## 5. `semantic/semtypes/`

**位置**: `memory_test.go`, `memory_internal_test.go`

**问题**: 使用旧式简单 ID `"a.go::A"`, `"b.go::B"` 等。

**需要修改**:
- [ ] 测试数据迁移为新格式

**优先级**: 低（测试数据，不影响接口）

---

## 6. `semantic/lspresolver/` / `semantic/symbolmap/` / `semantic/enrich/` / `semantic/semmgr/`

**状态**: 这些包不直接操作 ID 格式字符串，而是通过 `*basetypes.Node` / `*basetypes.Edge` 结构体工作 ✅ 无需修改。