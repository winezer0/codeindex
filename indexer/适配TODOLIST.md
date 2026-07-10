# 适配 TODO List — `indexer/`

## 1. `prefixer.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\indexer\prefixer.go:63`

**当前代码**:
```go
if !strings.HasPrefix(e.To, prefix) && !strings.HasPrefix(e.To, "UNRS::") && !strings.HasPrefix(e.To, "ext::") {
    e.To = prefix + e.To
}
```

**问题**: 
1. 硬编码 `"UNRS::"` 字符串——应使用 `basetypes.UnresolvedNodePrefix` 常量
2. `"ext::"` 是旧格式外部前缀，新格式外部节点应使用 `UNRS::...::[Origin:ext]` 格式

**需要修改**:
- [ ] 将 `"UNRS::"` 替换为 `basetypes.UnresolvedNodePrefix`
- [ ] 将 `"ext::"` 条件改为调用 `basetypes.IsUnresolvedTarget()` 或 `strings.HasPrefix(e.To, basetypes.UnresolvedNodePrefix)` + `basetypes.IsExternalOrigin()`
- [ ] 或改为新格式判断：若 `e.To` 符合 `UNRS::...::[Origin:ext]` 模式则不添加前缀

**优先级**: 高（生产核心路径，影响所有索引结果）

---

## 2. `dataflow.go`

**位置**: `C:\ISEC\Deving\mgcodesec\codeindex\indexer\dataflow.go`

**当前问题**: 多处硬编码 `"UNRS::"` 前缀判断：

| 行号 | 当前代码 | 需要修改 |
|------|----------|----------|
| 57 | `strings.HasPrefix(to, "UNRS::")` | 替换为 `repoutils.IsUnresolvedTarget(to)` |
| 57 | `strings.HasPrefix(to, "ext::")` | 替换为 `basetypes.IsExternalOrigin(to)` 或新格式判断 |
| 109 | `strings.HasPrefix(e.To, "UNRS::")` | 替换为 `repoutils.IsUnresolvedTarget(e.To)` |
| 129 | `strings.TrimPrefix(calleeText, "UNRS::")` | 替换为 `repoutils.UnresolvedName(calleeText)` |

**需要修改**:
- [ ] 第57行：更新两处前缀判断
- [ ] 第109行：更新前缀判断
- [ ] 第129行：更新名称提取——`TrimPrefix` 在新格式下会得到错误的字符串（`[function]::[name]::...` 而非纯 `name`）

**优先级**: 高（数据流处理，直接影响调用链准确性）

---

## 3. 新增适配：EncodeToNode/ToNodeID 的使用

当前 `codeindex/` 中**零处调用** `.EncodeToNode()` 和 `.ToNodeID()` 方法。这意味着主索引流程依赖 `parser/basetypes/node_emitter.go` 中的 `BuildNodeID`（内部调用 `ToNode.EncodeToNode`），但副作用是手动构造的 ToNode 可能不完整。

**需要修改**:
- [ ] 审计 `parser/basetypes/node_emitter.go` 中的 `NodeEmitter.NewNode()` 和 `BuildNodeID()` 是否已完整使用新格式字段——若是，索引器生成的节点 ID 已自动为新格式
- [ ] 确认索引完成后 `graph.AddBatch()` 写入的节点 ID 均为新格式

**优先级**: 低（需上游 `parser/basetypes` 确认）