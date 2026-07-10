# 适配 TODO List — `enhance/`

## 1. `enhance/boundary/epistemic_boundary.go`

**位置**: 第67行

**当前代码**:
```go
if strings.HasPrefix(targetID, "ext::") {
    return BoundaryExternal, true
}
```

**问题**: 使用旧格式 `ext::` 前缀判断外部边界。

**需要修改**:
- [ ] 改为 `basetypes.IsExternalOrigin(targetID)` 统一判断（此函数已兼容新旧格式）

**优先级**: 高

---

## 2. `enhance/modules/`

### `scanner.go`

**位置**: 第53行注释提到 `ext::` 旧格式

**问题**: 注释中描述输出格式为 `ext::`，但实际生成的 DOM 模块 ID 使用 `MakeEcoModuleNodeID`（在 `parser/basetypes/const_module_id.go` 中定义）。

**需要修改**:
- [ ] 确认 `MakeEcoModuleNodeID` 生产的是新格式 ID
- [ ] 如果使用新格式，更新第53行注释

**优先级**: 低（注释更新）

### `workspace.go`

**位置**: 第212行注释提到 `pkgws::` 前缀

**需要修改**:
- [ ] 如果 `pkgws::` 已经改为新格式，更新注释

**优先级**: 低

### `parse_gomod.go` / `parse_npm.go` / `parse_pnpm.go` / `parse_yarn.go` 等

**状态**: 这些文件处理模块元数据解析（版本号、依赖路径等），不直接处理节点 ID 格式 ✅ 无需修改

### `scanner_test.go`

**位置**: 第77-79, 835, 867行

**状态**: ✅ 已使用新格式 `"NODE::[module]::..."` 的测试数据

**无需修改**。

---

## 3. `enhance/entrypoints/`

**位置**: `entrypoints_test.go` 使用 `"f::upgrade"`, `"f::downgrade"`, `"p::Main"` 等旧式 ID

**需要修改**:
- [ ] 测试数据迁移为新格式

**优先级**: 低（测试数据）

---

## 4. `enhance/concurrency/`

**位置**: `concurrency_test.go:42` 使用 `"std::sync::RwLock<Data>"` 作为测试输入

**问题**: 测试数据中使用旧格式 `std::` 前缀字符串作为语言标准库模式的输入。

**需要修改**:
- [ ] 无——这是 Rust 语言中的 `std::sync` 模块名，不是节点 ID。✅ 无需修改。

---

## 5. `enhance/tsalias/` / `enhance/tsaliasutil/`

**状态**: 处理 TypeScript 路径别名解析，不涉及节点 ID 格式 ✅ 无需修改

---

## 6. `enhance/zeroedge/`

**状态**: 零边分析，通过 `graph_store.Store` 接口工作，不直接操作 ID 格式 ✅ 无需修改