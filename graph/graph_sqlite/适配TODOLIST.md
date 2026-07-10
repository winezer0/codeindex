# 适配 TODO List — `graph/graph_sqlite/`

## 1. `store.go` — `EdgesWithUnresolvedTarget()`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\graph_sqlite\store.go:1277`

**当前代码**:
```sql
(to_id >= 'UNRS::' AND to_id < 'UNRS:;') OR to_id LIKE '%::UNRS::%'
```

**问题**: SQL 查询使用纯字符串前缀扫描 `UNRS::` 范围。新统一格式 `UNRS::[kind]::[name]::...` 也以 `UNRS::` 开头，所以该范围扫描仍能覆盖新格式。但 `LIKE '%::UNRS::%'` 模式可能漏掉新格式中的某些复合前缀情况。

**需要修改**:
- [ ] 验证范围扫描 `'UNRS::'` 到 `'UNRS:;'` 是否仍能覆盖新格式 `UNRS::[kind]::...`（是——因为 `::` 之后是 `[`，ASCII 中 `[` < `;`）
- [ ] 测试用例中添加新格式 `UNRS::[function]::...` 格式的边数据确认扫描范围
- [ ] 考虑添加索引优化：新格式的 UNRS 边数量可能变化

**优先级**: 高（核心查询功能）

---

## 2. `store_aggregators.go` — externalCallTargetPredicate

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\graph_sqlite\store_aggregators.go:401`

**当前代码**:
```sql
const externalCallTargetPredicate = `(to_id GLOB 'dep::*' OR to_id GLOB 'ext::*' OR to_id GLOB 'std::*' OR ...)`
```

**问题**: 使用旧前缀 `dep::`, `ext::`, `std::` 匹配外部调用目标。

**需要修改**:
- [ ] 新格式下外部节点使用 `Origin` 字段（`[Origin:std]`, `[Origin:ext]`），SQL 查询需要调整为：
  ```sql
  (to_id GLOB 'UNRS::*::[Origin:std]*' OR to_id GLOB 'UNRS::*::[Origin:ext]*')
  ```
  或通过 `basetypes.IsExternalOrigin()` 使用统一判断逻辑
- [ ] 或继续保留旧格式兼容，新增新格式匹配分支

**优先级**: 高（聚合查询准确度）

---

## 3. 测试数据

**涉及文件**: `external_call_candidates_test.go`, `store_reffacts_test.go`, `wal_checkpoint_test.go`, `proxy_filter_test.go`

**当前问题**: 使用旧式简单 ID：
- `"external-call::dep::github.com/a/b"`（`external_call_candidates_test.go:25`）
- `"a.go::A"`, `"fa::A"`, `"shared::T"`（`store_reffacts_test.go`，旧式 file::name）
- `fmt.Sprintf("pkg/f.go::Sym%d", i)`（`wal_checkpoint_test.go`，旧式拼接）

**需要修改**:
- [ ] `external_call_candidates_test.go`: 更新 `"external-call::dep::..."` → 新 `UNRS::[module]::...` 格式
- [ ] `store_reffacts_test.go`: 简单 ID → 新的统一格式
- [ ] `wal_checkpoint_test.go`: `"pkg/f.go::Sym%d"` → `"NODE::[function]::[Sym%d]::[pkg/f.go]::[0]::[0]"`
- [ ] `proxy_filter_test.go`: `ProxyNodeID` 更新后同步测试

**优先级**: 中（测试数据，不影响生产）