# 适配 TODO List — `parser/basetypes/`（codeindex 依赖的上游包）

**本文件不是 `codeindex/` 内的包**，但 `codeindex` 所有包的格式适配最终依赖 `parser/basetypes/` 的实现。以下是为支持 `codeindex` 适配，`parser/basetypes/` 需要完成的修改。

---

## 1. `tonode_id.go` — EncodeToNode() 字段对齐

**当前输出字段**: `QualName`, `PkgName`, `TypeName`, `Method`, `OwnerID`, `ImportType`, `Language`, `PosIndex`, `ScopeStart`, `ArgCount`, `Alias`, `Origin`, `Version`, `Slug`

**设计文档指定字段**（NODE_ID统一格式设计方案.md）:
- `QualName`, `Package`, `TypeName`, `Method`, `OwnerID`, `Service`, `ImportType`, `ImportPath`, `Language`, `PkgName`, `PosIndex`, `ScopeStart`, `ArgCount`, `Alias`

**字段差异分析**:

| 设计文档字段 | 当前状态 | 动作 |
|-------------|----------|------|
| `Package` | 当前用 `PkgName` 输出 | **字段名不一致**——设计文档用 `Package:`，当前用 `PkgName:`。需要决定统一使用哪个 key 名 |
| `Service` | 不存在 | **缺失**——需在 ToNode 结构体增加 `Service` 字段，或在 EncodeToNode 中添加 |
| `ImportPath` | 不存在 | **缺失**——当前导入路径存在 `PkgName` 字段中。需增加 `ImportPath` 字段或改用新 key |
| 其余字段 | 已有 | ✅ 已对齐 |

**需要修改**:
- [ ] 决定 `Package` vs `PkgName` 的 key 名策略
- [ ] 若使用 `Package`：`EncodeToNode()` 增加 `::[Package:xxx]` 输出（同时保留 `PkgName` 或作为别名）
- [ ] 若使用 `PkgName`：更新设计文档
- [ ] 增加 `Service` 字段的编码/解码支持
- [ ] 增加 `ImportPath` 字段的编码/解码支持

**优先级**: ❗️关键（格式规范）

---

## 2. `tonode_id_parse.go` — ParseUnifiedNodeID() 字段对齐

**当前解析字段**: `QualName`, `PkgName`, `TypeName`, `Method`, `OwnerID`, `ImportType`, `Language`, `PosIndex`, `ScopeStart`, `ArgCount`, `Alias`, `Origin`, `Version`, `Slug`

**需要新增解析**:
- [ ] `Service` key 解析（映射到 `ToNode.Service` 或 `ToNode.TypeName`）
- [ ] `ImportPath` key 解析（映射到 `ToNode.ImportPath` 或 `ToNode.PkgName`）
- [ ] `Package` key 解析（若统一使用 `Package` 替代 `PkgName`）

**优先级**: ❗️关键（格式规范）

---

## 3. `tonode.go` — ToNode 结构体

**当前结构体字段**: `ID`, `IsResolved`, `Name`, `QualName`, `FilePath`, `StartLine`, `StartCol`, `ImportType`, `PkgName`, `TypeName`, `Method`, `Alias`, `Origin`, `ArgCount`, `OwnerID`, `PosIndex`, `ScopeStart`, `NodeKind`, `Language`, `Version`, `Slug`

**可能需要新增**:
- [ ] `Service string` — gRPC 服务名（当前存储在 `TypeName` 中作为权宜之计）
- [ ] `ImportPath string` — 单独的导入路径字段（当前存储在 `PkgName` 中）

**优先级**: 中

---

## 4. `const_proxy_id.go` — ProxyRemoteID()

**位置**: 第46-49行

**当前代码**:
```go
func ProxyRemoteID(tn ToNode) string {
    if tn.PkgName != "" {
        return tn.PkgName + "/" + tn.FilePath + "::" + tn.Name
    }
    return tn.FilePath + "::" + tn.Name
}
```

**问题**: 使用旧格式 `filePath::name` 的拼接方式重建 ID。

**需要修改**:
- [ ] 改为使用 `tn.EncodeToNode()` 或构造新格式 ID
- [ ] `tn.PkgName + "/" + tn.EncodeToNode()`（保持多仓库前缀格式）

**优先级**: 高（影响跨仓库缝合）

---

## 5. `const_resolved.go` — 前缀常量

**目前定义**: `ResolvedNode = "NODE"`, `ResolvedNodePrefix = "NODE::"`, `UnresolvedNode = "UNRS"`, `UnresolvedNodePrefix = "UNRS::"`

**状态**: ✅ 已定义，codeindex 中部分代码已使用

**建议**:
- [ ] 移除 `codeindex/resolver/resolver_types.go` 和 `codeindex/graph/repoutils/unresolved.go` 中的重复常量定义

**优先级**: 中（代码统一性）