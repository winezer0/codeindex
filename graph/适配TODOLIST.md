# 适配 TODO List — `graph/graph_store/`

## 接口层

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\graph_store\iface_store.go`

**状态**: `Store` 接口的方法签名均基于 `*basetypes.Node` / `*basetypes.Edge`，这些类型已经封装了新格式的 Node ID。接口层**无需修改**。

**需要关注**:
- [ ] `EdgesWithUnresolvedTarget()` 接口注释（第137-139行）提到了 "To 前缀为 UNRS::"——注释内容对新格式仍有兼容性，但建议更新以更准确描述新格式判定逻辑
- [ ] 如果需要新增基于统一格式的查询能力（如按 `Origin` 字段过滤），需新增接口方法

**优先级**: 低（接口层不涉及格式实现细节）

---

## 2. `graph/repoutils/` — 核心适配层

### `unresolved.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\repoutils\unresolved.go`

**当前代码分析**:

| 函数 | 行号 | 当前行为 | 适配状态 |
|------|------|----------|----------|
| `legacyUnresolvedPrefix` | 12 | 常量 `"UNRS::"`，与 `basetypes.UnresolvedNodePrefix` 相同 | 冗余——可移除或改为别名 |
| `IsUnresolvedTarget` | 19 | 检查 `UNRS::` 前缀和 `::UNRS::` 复合格式 | ✅ 兼容新格式（新格式也以 `UNRS::` 开头） |
| `UnresolvedName` | 38 | 提取 UNRS:: 后的符号名称 | ✅ 兼容——`effectiveUnresolvedName` 已使用 `ParseUnifiedNodeID` 处理新格式 |
| `effectiveUnresolvedName` | 53 | 新→旧格式转换桥 | ✅ 核心适配：使用 `ParseUnifiedNodeID` |
| `UnresolvedPkgName` | 97 | 提取多仓库前缀 | ✅ 工作正常 |

**需要修改**:
- [ ] 移除冗余的 `legacyUnresolvedPrefix`（第12行），统一使用 `basetypes.UnresolvedNodePrefix`
- [ ] `effectiveUnresolvedName`（第53-93行）：扩展 `KindImport` 分支以支持新格式的 `ImportPath` 命名字段
- [ ] 补充对新格式 `[Package:xxx]` 字段的支持（当前 `effectiveUnresolvedName` 使用 `tn.PkgName`，但设计文档使用 `Package` 字段名）
- [ ] 测试用例：补充新格式 `UNRS::[kind]::[name]::...` 的解析测试

**优先级**: 高（核心适配层）

### `prefix.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\repoutils\prefix.go`

**状态**: 路径前缀处理，与 Node ID 格式无关 ✅ 无需修改

---

## 3. `graph/storetest/` — 测试套件

**位置**: `storetest.go`, `backend_resolver.go`

**问题**: 使用旧式简单 ID 如 `"a.go::Caller"`, `"ext::npm/foo::bar"` 等。

**需要修改**:
- [ ] `storetest.go`: 全部测试数据 ID 迁移为新统一格式；预计影响~50+ 测试用例
- [ ] `backend_resolver.go`: 第229行 `"ext::npm/foo::bar"` → `"UNRS::[module]::[npm/foo]::[]::[0]::[0]::[Origin:ext]"`

**优先级**: 中（测试数据、兼容性套件）

---

## 4. `graph/estimate/`

**位置**: `estimate_bytes_size.go`

**状态**: 存储大小估算，不涉及格式 ✅ 无需修改