# 持久化节点 ToNode 规范化实施方案

> 状态：P0–P3 已完成，严格持久化节点规范化已提交
>
> 基线：2026-08-24

## 1. 当前结论

本轮采用一次性严格修复，不保留历史 ID 兼容模式。

- `ToNode` 是唯一的 ID 编码契约；持久化节点必须是完整、可逆的 canonical `NODE::...`。
- `Node.ID` 必须与当前 `Node` 字段投影出的 `ToNode` 完全一致。
- `ToNode.Method` 仅用于边目标在解析、重定向前的符号读取；节点物化后使用 `Node.Name`，不把 `Method` 写入节点身份。
- `ImportType`、`Alias`、`Version`、`PosIndex` 等 ToNode-only 字段不能从 `Node.Meta` 猜测，也不能作为持久化节点缺失字段的兼容依据。
- 未解析目标只能作为完整 canonical `UNRS` 的 `Edge.To` 存在，禁止写入 Node 表；opaque ID 仅允许用于明确标注的 unscoped
  临时测试对象。
- 旧数据库、旧快照和旧 scoped fixture 不迁移、不回填、不双写，必须按当前 parser/indexer/resolver 重新构建。

## 2. 实施状态

### P0：统一规范与校验门面（已完成）

涉及 `parser/basetypes` 与 `codeindex/graph/graph_store`：

1. 复用 `ToNode.ToNodeID`、`ToNodeIDWithContext`、`ParseToNode` 和 `Node.InitID`，不新增第二套 ID 生成器。
2. 增加 `ValidatePersistedNode`，在持久化边界校验 ID、字段、Scope 和节点类型。
3. 拒绝 malformed、opaque、`UNRS` 节点 ID 以及 ID 与节点投影不一致的记录。
4. 增加字段不一致、Scope 冲突、未解析节点和 round-trip 测试。

### P1：接入生产写入链路（已完成）

涉及 `graph_memory`、`graph_sqlite`、shadow/staging 和 `indexer/scopedWriter`：

1. `AddNodeContext`、批量写入、shadow 写入和 staging replacement 统一调用校验。
2. `scopedWriter` 只负责补充 Scope 和落库前规范化，不从 Meta 猜测身份，不强制重写已有节点的历史 ID。
3. `WorkspaceRoot` 的 `pkgws::...` 只作为 modulelink 中间 ID；进入 scoped graph 前生成 canonical `NODE`，并由回归测试保护。
4. parser 最终阶段在 endpoint enrichment 完成后统一 canonicalize，避免中间阶段重建 ID 破坏索引。

### P1：生产 synthetic 节点收口（已完成）

涉及 parser builtin/std、resolver builtin/external/receiver/factory、module/contract/route 节点：

- 清除 `UNRS` 伪文件路径和不可表达的临时身份字段。
- 填充 `Node` 能表达的 `Name`、`QualName`、`PkgName`、`TypeName`、语言、来源和参数数量。
- 方法节点物化使用 `Name=methodName`、`QualName=package.type.method`，不再依赖 `ToNode.Method` 形成节点 ID。
- 通过 `RetargetEdge` 和 `ReindexEdgesContext` 原子更新边及索引。
- 增加 Go receiver、跨包嵌入方法、标准库 receiver、Java/Kotlin Runtime 和方法候选流回归测试。

### P2：fixture 与查询契约（已完成）

涉及 `graph/graphquery` 及相关 conformance 测试：

- scoped fixture 改用完整 canonical `NODE` ID，并同步更新边和查询起点。
- unscoped 查询临时对象可继续使用 opaque ID，但必须有明确范围说明。
- 清理遗留 graphquery 测试夹具，补充 WorkspaceRoot 经 scopedWriter 落库的回归。

### P3：最终验收（已完成，仅验收）

不新增生产算法、不做数据库迁移。按以下顺序执行：

1. parser 全包 `go test ./...`、`go vet ./...`。
2. semantic 全包 `go test ./...`、`go vet ./...`。
3. codeindex 全包 `go test ./...`、`go vet ./...`。
4. 高风险包执行 `go test -race`：`graph/graph_store`、`graph/graph_memory`、`graph/graph_sqlite`、`indexer`、
   `testdata-indexer`。
5. 检查 `git diff --check`、调试文件、未纳入范围的临时产物和三套子项目状态。
6. 分别提交 parser、semantic、codeindex，再提交父仓库子模块指针。

## 3. 依赖关系

```text
basetypes ToNode 契约
        ↓
graph_store 持久化校验
        ↓
Memory / SQLite / shadow / scopedWriter
        ↓
parser 最终 ID、resolver synthetic、indexer 边重定向
        ↓
fixture 回归与全包验收
        ↓
分层提交
```

## 4. 不在本轮实施

- 不新增 `CanonicalNodeID` 第二生成器或兼容解析器。
- 不保留旧方法 ID、裸 `UNRS::<name>`、opaque scoped ID 的兼容分支。
- 不做历史数据库迁移、ID 回填、双格式写入或 P3 生产算法。
- 不把所有 unscoped 测试临时对象强行改造成生产节点。

## 5. 验收标准

- 所有生产 scoped Node 均为严格 canonical `NODE`，且 `ValidatePersistedNode` 通过。
- `UNRS` 只出现在 unresolved `Edge.To`，不出现在 Node 表。
- WorkspaceRoot、shadow、staging、retarget 和 SQLite 索引保持一致。
- parser、semantic、codeindex 全包测试和 vet 通过；高风险包 race 通过。
- 旧数据明确要求重建，不存在历史兼容逻辑。
