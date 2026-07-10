# 适配 TODO List — `graph/graph_memory/`

## 背景：新格式定义

| 项目 | 格式 | 说明 |
|------|------|------|
| 已解析节点 | `NODE::[K]::[N]::[F]::[L]::[C]::[Key:value]*` | 前缀 `NODE` |
| 未解析目标 | `UNRS::[K]::[N]::[F]::[L]::[C]::[Key:value]*` | 前缀 `UNRS` |
| 命名字段(新) | `QualName`, `Package`, `TypeName`, `Method`, `OwnerID`, `Service`, `ImportType`, `ImportPath`, `Language`, `PkgName`, `PosIndex`, `ScopeStart`, `ArgCount`, `Alias` |
| 命名字段(已有) | 同上 + `Origin`, `Version`, `Slug`（当前 `EncodeToNode` 实际输出） |

旧格式为 41 种短格式前缀（FUNC::, METH::, CALL::, TYPE::, FIELD::, 等）和域特定前缀（ext::, dep::, std::, grpc::, http:: 等）。

---

## 1. `graph_methods_edges.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\graph\graph_memory\graph_methods_edges.go:15`

**当前问题**: `EdgesWithUnresolvedTarget()` 使用 `repoutils.IsUnresolvedTarget(e.To)` 过滤 UNRS:: 边——当前实现已兼容裸 UNRS:: 和新统一格式。

**状态**: ✅ 已兼容——`repoutils.IsUnresolvedTarget` 同时处理 `UNRS::<name>` 和 `UNRS::[kind]::[name]::...`。

---

## 2. 测试数据

**涉及文件**: `all_idempotency_test.go`, `bench_test.go`, `bench_lowmem_test.go`, `graph_graph_test.go`, `graph_methods_reindex_concurrent_test.go`

**当前问题**: 大量使用旧式简单 ID：
- `"a::A"`, `"b::B"`（简单 file::name 格式）
- `fmt.Sprintf("file%d.go::func%d", i/10, i)`（旧式拼接）
- `"UNRS::real"`, `"UNRS::shared"`（裸 UNRS 格式）

**需要修改**:
- [ ] 生产代码注入的 Node ID 使用新格式后，这些测试数据需要更新为新的统一格式
- [ ] `"a::A"` → `"NODE::[function]::[A]::[a.go]::[0]::[0]"` 或类似
- [ ] 简单的 `"UNRS::real"` → `"UNRS::[function]::[real]::[]::[0]::[0]"`
- [ ] 测试数据迁移应考虑：这些 ID 需被 `GetNode` 查到，或作为边目标

**优先级**: 低（测试数据，生产逻辑不受影响）

---

## 3. 测试: `graph_excludes_proxynodes_test.go`

**涉及**: `ProxyNodeID` 使用

**需要修改**:
- [ ] `ProxyNodeID` 当前在 `parser/basetypes/const_proxy_id.go` 中使用旧格式重建 FilePath::name 格式。若新格式改变了代理节点 ID 的编码方式，需同时更新 `ProxyNodeID` 和本测试。

**优先级**: 中（取决于 `const_proxy_id.go` 的适配计划）