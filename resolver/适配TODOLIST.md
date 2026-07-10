# 适配 TODO List — `resolver/`

`resolver/` 是受 Node ID 格式影响最大的包，大量代码直接操作 `UNRS::` 前缀和 `ext::`/`dep::`/`std::` 等旧格式前缀。

## 1. 核心常量替换

### `resolver_types.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\resolver\resolver_types.go:13`

**当前代码**:
```go
const unresolvedPrefix = "UNRS::"
```

**问题**: 与 `basetypes.UnresolvedNodePrefix` 重复。

**需要修改**:
- [ ] 移除 `unresolvedPrefix` 常量，统一使用 `basetypes.UnresolvedNodePrefix`
- [ ] 确认所有引用 `unresolvedPrefix` 的地方同步更新（搜索 `resolver` 包内引用）

**优先级**: 高（代码统一性）

---

## 2. `resolver_resolve.go` — 核心解析路由

**位置**: 第35-37行

**当前代码**:
```go
stubKeys = append(stubKeys, basetypes.UnresolvedNodePrefix+n.Name)  // ✅ 已使用常量
stubKeys = append(stubKeys, n.PkgName+"::"+basetypes.UnresolvedNodePrefix+n.Name)
```

**问题**: 第二行假设 `UNRS::<name>` 格式（裸 UNRS 后直接跟名称）。新格式下 `UNRS::[function]::[name]::...` 的 stub key 应不同。

**需要修改**:
- [ ] 第37行：新格式下 stub key 应为 `n.PkgName + "::" + basetypes.UnresolvedNodePrefix + "[" + string(n.Kind) + "]::[" + n.Name + "]::[" + n.FilePath + "]::[" + strconv.Itoa(n.StartLine) + "]::[0]"`
  - 或简化为 `ToNode{...}.EncodeToNode()` 生成完整 ID
  - 但当前 `GetInEdges(key)` 的 key 匹配机制需要理解：边目标 `e.To` 必须精确匹配 stub key 才能被查询到
  - 这意味着解析器需要知道新格式的完整 ID 格式来构造 stub key

**这是一个关键设计决策**: 在旧格式中，stub key 是 `UNRS::<name>`（纯名称），边目标也是 `UNRS::<name>`，所以 `GetInEdges(key)` 精确匹配。新格式中，边目标变成了 `UNRS::[function]::[name]::[file]::[line]::[col]::[Key:value]*`，stub key 无法精确匹配（因为 `[file]`, `[line]`, `[col]` 等字段对每个边目标不同）。

**解决方案**:
- 方案 A：修改 `GetInEdges` 支持前缀匹配（而非精确匹配）
- 方案 B：保留旧格式 stub key 作为边目标，仅在新格式中扩展
- 方案 C：用 `ToNode{...}.EncodeToNode()` 生成完整统一格式的 stub key，但缺失 `filePath`, `line`, `col` 信息

**需要修改**:
- [ ] 设计并实现 stub key 策略（方案 A/B/C 之一）
- [ ] 若选方案 A：修改 `graph_memory` 和 `graph_sqlite` 的 `GetInEdges` 方法

**优先级**: ❗️关键（解析器核心功能）

---

## 3. `resolver_all.go` — 全量解析调度

**位置**: 第67-74行

**状态**: ✅ 已使用 `r.graph.EdgesWithUnresolvedTarget()` 迭代，该接口已兼容新格式。

**无需修改**。

---

## 4. `resolver_build.go` — 索引构建

**位置**: 第87行, 第141行, 第150行

**当前问题**:
- 第87行：`ParseUnifiedNodeID(id)` ✅ 已兼容新格式
- 第141行：`strings.HasPrefix(repoutils.UnresolvedName(e.To), "import::")` — 使用 `UnresolvedName` 提取后再检查 `import::` 前缀
- 第150行：`strings.HasPrefix(e.To, "ext::")` — 旧格式外部前缀

**需要修改**:
- [ ] 第141行：`repoutils.UnresolvedName` 已通过 `effectiveUnresolvedName` 转换新→旧路由，所以当前工作正常。但若停止旧格式转换，需改为直接检查 `ParseUnifiedNodeID(e.To).NodeKind == KindImport`
- [ ] 第150行：改为检查 `basetypes.IsExternalOrigin(e.To)` 或 `ParseUnifiedNodeID(e.To).Origin`

**优先级**: 中（取决于 `effectiveUnresolvedName` 的适配策略）

---

## 5. `resolver_imports.go` — 导入解析

**位置**: 第29-34, 第71, 第73-79, 第184-190行

**当前问题**: 
- 多处手动构造 `ToNode{...}.ToString()` 而非使用 `MakeToNode*` 辅助函数
- 第29行：`ToNode{KindImport, Name:importPath, PkgName:importPath, OriginExt}`
- 第73行：`ToNode{KindFunction, Name:fromStub, PkgName:importPath, OriginExt}`
- 第71行：✅ 已使用 `MakeToNodeBASE`
- 第184行：`ToNode{KindImport, Name:impPath, PkgName:impPath, OriginExt}`

**需要修改**:
- [ ] 第29行：改为 `MakeToNodeIMPORT(importPath, importPath, "package")`
- [ ] 第73行：根据场景选择 `MakeToNodeCALL` 或 `MakeToNodeUNRESOLVED`
- [ ] 第184行：改为 `MakeToNodeIMPORT(impPath, impPath, "package")`
- [ ] 检查 `.ToString()` 调用——在新格式下 `ToString()` 可能返回 `NODE::...` 或 `UNRS::...`，需确认下游逻辑能正确处理

**优先级**: 高（代码整洁性，防止格式不一致）

---

## 6. `resolver_func.go` / `resolver_functioncall.go` / `resolver_methodcall.go`

**状态**: 这些文件通过 `resolveEdge` 路由工作，不直接操作格式字符串 ✅ 核心逻辑无需修改。

**但需验证**:
- [ ] 函数名匹配逻辑是否兼容新格式解析后的结果
- [ ] 方法接收者匹配是否兼容新格式的 `TypeName` 字段

**优先级**: 低（但需验证）

---

## 7. `external_calls.go` — 外部调用合成

**位置**: 第64行, 第123行, 第260行

**当前问题**:
- 第64行：`const externalCallPrefix = "external-call::"` — 旧格式前缀
- 第123行：`strings.HasPrefix(e.To, externalCallPrefix)` — 旧格式检查
- 第260行：类似的旧格式前缀检查

**需要修改**:
- [ ] 将 `externalCallPrefix` 改为新格式，如 `"UNRS::[module]::"` 或造一个独特的新格式模式
- [ ] 所有 `HasPrefix` 检查改为新格式

**优先级**: 高（影响外部调用链分析）

---

## 8. `cross_pkg_guard.go` — 跨包守卫

**位置**: 第216-218行

**当前代码**:
```go
strings.HasPrefix(e.To, "ext::")
strings.HasPrefix(e.To, "dep::")
```

**需要修改**:
- [ ] 改为 `basetypes.IsExternalOrigin(e.To)` 统一判断（此函数已兼容新旧格式）
- [ ] 或解析新格式：`ParseUnifiedNodeID(e.To).Origin != ""`

**优先级**: 高

---

## 9. `go_builtins_attribution.go` — 内置函数归因

**位置**: 第104, 107行

**当前代码**:
```go
strings.HasPrefix(e.To, "UNRS::")        // 第104行
strings.TrimPrefix(e.To, "UNRS::")       // 第107行
```

**问题**: 硬编码 `"UNRS::"`，`TrimPrefix` 在新格式下会得到错误字符串。

**需要修改**:
- [ ] 第104行：改为 `repoutils.IsUnresolvedTarget(e.To)`
- [ ] 第107行：改为 `repoutils.UnresolvedName(e.To)`（⚠️ 注意：`UnresolvedName` 返回的是名称，不是剩余 ID 段）

**优先级**: 高

---

## 10. `generic_param_bind.go` — 泛型参数绑定

**位置**: 第78, 81行

**问题**: 同 `go_builtins_attribution.go`——硬编码 `strings.TrimPrefix(e.To, "UNRS::")`。

**需要修改**:
- [ ] 改为 `repoutils.UnresolvedName(e.To)` 或 `ParseUnifiedNodeID(e.To).Name`

**优先级**: 高

---

## 11. `relative_imports.go` — 相对导入解析

**位置**: 第86, 89, 93, 113-121行

**当前问题**:
- 第86行：`strings.HasPrefix(e.To, "UNRS::pyrel::")` — 旧格式混合前缀
- 第93行：`strings.HasPrefix(e.To, "ext::")` — 旧格式
- 第115-121行：手动构造 `ToNode{...}.ToString()` — 应改为 `MakeToNodeIMPORT`

**需要修改**:
- [ ] 第86行：新格式下 `pyrel::` 应编码为 `UNRS::[import]::[path]::...::[ImportType:relative]`，检查方式改为 `ParseUnifiedNodeID(e.To)`
- [ ] 第93行：改为 `basetypes.IsExternalOrigin(e.To)`
- [ ] 第115行：改为 `MakeToNodeIMPORT(importPath, importPath, "relative")`

**优先级**: 高（影响 Python 解析）

---

## 12. `cross_repo_cache.go` / `cross_repo_resolve.go` / `cross_repo.go`

**位置**: 
- `cross_repo_cache.go:50-51`：`strings.HasPrefix(t, "import::")`
- `cross_repo_resolve.go:33-34`：`strings.HasPrefix(target, "import::")`
- `cross_repo.go:341`：`strings.HasPrefix(e.To, unresolvedPrefix)`

**需要修改**:
- [ ] `cross_repo_cache.go:50`：改为 `ParseUnifiedNodeID(t).NodeKind == basetypes.KindImport`
- [ ] `cross_repo_resolve.go:33`：同上
- [ ] `cross_repo.go:341`：`unresolvedPrefix` 移除后改为 `repoutils.IsUnresolvedTarget(e.To)`

**优先级**: 高

---

## 13. `event_channel_calls.go` — 事件通道调用

**位置**: 第165, 180, 189行

**当前代码**: `strings.HasPrefix(id, "event::pubsub::")`

**需要修改**:
- [ ] 新格式下事件通道 ID 应编码为 `UNRS::[event]::[name]::...`，检查方式改为 `ParseUnifiedNodeID(id).NodeKind == basetypes.KindEvent`
- [ ] 或保留 `event::pubsub::` 作为域特定 ID（非标准图节点 ID）

**优先级**: 中（取决于设计决策）

---

## 14. `module_attribution.go` — 模块归因

**位置**: 第245-253, 280行

**当前代码**: 检查 `"module::python:stdlib"`, `"module::pypi:"` 等旧格式

**状态**: 第280行已使用 `ParseUnifiedNodeID(to)` ✅ 但前面的 HasPrefix 检查还是旧格式。

**需要修改**:
- [ ] 第245-253行：改为 `ParseUnifiedNodeID(id).NodeKind == basetypes.KindModule` 配合 `Language` 字段检查

**优先级**: 中

---

## 15. 其他文件 — 快速检查

| 文件 | 行号 | 问题 | 优先级 |
|------|------|------|--------|
| `resolver_builtin.go` | 49 | ✅ 已使用 `MakeToNodeBUILTIN` | - |
| `resolver_cache.go` | 31-32 | 注释提到 `UNRS::` 旧格式 | 低 |
| `external_call_attribution.go` | 112,136 | ✅ 已使用 MakeToNodeMODULE/BASE | - |
| `external_call_attribution.go` | 156,192-193 | `"ext::"` 映射和 HasPrefix | 高 |
| `temporal_orphans.go` | 67 | `temporalStubPrefix` 旧格式 | 中 |
| `bare_name_scope_bind.go` | 200 | ✅ 已使用 `ParseToNode` | - |

---

## 16. 测试文件 — 总体

**涉及 30+ 测试文件**，大量使用旧式 ID 如 `"UNRS::import::utils"`, `"UNRS::import::github.com/foo/bar"`, `"builtin::js::array::push"` 等。

**需要统一修改**:
- [ ] 所有测试中的 `"UNRS::import::<path>"` → `"UNRS::[import]::[<path>]::[]::[0]::[0]::[ImportType:package]"`
- [ ] 所有测试中的 `"UNRS::<name>"` → `"UNRS::[function]::[<name>]::[]::[0]::[0]"`
- [ ] 测试中的 `"ext::..."` 等 → 新格式 `UNRS::...::[Origin:ext]`
- [ ] 测试中的简单 `"a::A"`, `"b::B"` 等 → 新格式 NODE::/UNRS::

**优先级**: 中（不影响生产，但 CI 需要适配后通过）