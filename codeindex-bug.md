# codeindex 代码缺陷与待修复问题

> 分析日期: 2026-07-20
> 测试基础: 1074 tests passing in 49 packages
> 参考: TOFIXLIST.md, implementation-notes.md

---

## 当前复核状态（2026-07-20）

| 编号 | 状态 | 当前说明 |
|------|------|----------|
| B1 | 部分修复 / 原预期不成立 | Python 分支重复已清理为统一目录包名规则；Python 没有标准 `package` 声明，因此“不读取 package 声明”不作为缺陷处理。 |
| B2 | 已修复 | `shouldSkipDir` 已在 `rel == "."` 时返回 `false`，隐藏根目录不会被跳过。 |
| B3 | 已修复 | `rebuildOrderLocked` 已移除，排序重建逻辑留在 `ScanRepo` 持锁区域内。 |
| B4 | 已修复 | `dependencies` 已移除未使用的 `root` 参数。 |
| B5 | 已修复 | `callerWorkspace` 不再把 `PkgName` 当作 workspace ID 回退。 |
| B6 | 已修复 | `Indexer.Close()` 已增加 `sync.Once`、关闭状态检查和索引/关闭互斥保护。 |
| B7 | 已修复 | `NodeResolver` 优先按 `WorkspaceID` 索引，缺失时才回退 `RepoPrefix`。 |
| B8 | 已修复 | `UnresolvedName` 的 `DEBUG` stderr 输出已删除。 |
| A1 | 已修复本轮范围 | `PackageIndex` 已补充 Rust/PHP/Kotlin/C#/C/C++ include 索引与跨语言导入名归一化；未支持语言仍按 F5 管理。 |
| A2 / F1 | 已加质量门 | 本地文件解析已先于 external 物化；新增回归测试覆盖 C/C++ header include 命中本地文件后不得被 external 覆盖。 |
| A3 / F2 | 已加质量门 | `text_matched/speculative` 预算已清零；新增 speculative 边元数据质量门，要求 `speculative=true` 与 `resolver_reason`。 |
| A4 | 已建立质量门 | `testdata-indexer` 已禁止 `contains -> external module`，当前报告未发现该类边。 |
| A5 | 已修复 | `modulelink` 已改为模块路径集合匹配器，按 import 路径逐段回退查找最长前缀，避免每个 import 线性扫描全部候选。 |
| A6 | 仍存在 / 设计权衡 | 契约注册表仍按当前正确性优先策略重建。 |
| F3 | 已修复本轮范围 | resolver、crossrepo、importlink 的 ambiguous fallback 已记录 `candidate_count`、`candidate_ids`、`candidate_source` 和 `resolver_reason`。 |
| F4 | 已接入 CLI | `graph/edgequery` 已支持 `min_confidence`（按 Origin/Tier 派生分）、`include_speculative`、`only_precise`、Origin/Tier allowlist；`cmd/codeindex` JSON 输出已接入对应过滤参数。 |
| F5 | 仍存在 | Dart/Groovy/Ruby/Scala 仍为 unsupported，但测试报告已显式说明原因。 |

---

## 一、逻辑缺陷（Bug）

### B1. `PackageIndex.scanDir` — Python 包名检测分支无分化

**文件**: `precontext/pkgindex/packageindex.go:108-119`

```go
case ".py":
    if name == "__init__.py" {
        pkgName = idx.dirToPkg(relDir)   // 分支 A
        lang = "python"
    } else {
        pkgName = idx.dirToPkg(relDir)   // 分支 B — 与 A 完全一样
        lang = "python"
    }
```

**问题**: `if/else` 两个分支执行完全相同的代码，`__init__.py` 的特殊处理未生效。

**预期**: `__init__.py` 应该使用目录名作为包名（当前已实现），但普通 `.py` 文件也应从 `package` 声明提取包名而非仅依赖目录结构。当前行为导致所有 Python 文件的包名都来自目录路径，忽略了 `package` 声明。

**影响**: Python 包名索引不精确，影响 import 解析的准确性。

**修复方向**: 普通 `.py` 文件应像 `.go` 一样读取文件内容提取 `package` 声明。

---

### B2. `shouldSkipDir` — 根目录为隐藏目录时被误跳过

**文件**: `precontext/projectindex/projectindex.go:106-125`

```go
func shouldSkipDir(root, path string) bool {
    ...
    base := filepath.Base(rel)
    if strings.HasPrefix(base, ".") {
        return true   // 缺少 rel != "." 检查
    }
    ...
}
```

**对比**: `precontext/pkgindex/packageindex.go:72` 正确包含了 `rel != "."` 检查。

**影响**: 如果仓库根目录本身是隐藏目录（如 `.repo`、`.project`），`shouldSkipDir` 会返回 `true`，导致整个仓库被跳过，项目边界扫描失效。

**修复方向**: 增加 `if strings.HasPrefix(base, ".") && rel != "."` 检查，与 `PackageIndex.ScanRepo` 保持一致。

---

### B3. `rebuildOrderLocked` — 锁约定隐式且脆弱

**文件**: `precontext/projectindex/projectindex.go:96-104`

```go
func (idx *Index) rebuildOrderLocked() {
    idx.ordered = idx.ordered[:0]   // 假设调用者已持有 idx.mu 写锁
    ...
}
```

**问题**: 函数名 `*Locked` 后缀暗示调用者已持有锁，但 Go 无编译期检查。如果未来新增调用路径忘记加锁，会引发数据竞争。

**风险**: 当前仅 `ScanRepo`（持有写锁）调用此函数，但函数签名无法阻止误用。

**修复方向**: 考虑将 `rebuildOrderLocked` 改为内部调用，或加 `sync.Locker` 参数强制传锁。

---

### B4. `dependencies()` — 死参数 `root`

**文件**: `precontext/parserctx/builder.go:96-102`

```go
func dependencies(root string, specs []manifest.Spec) map[string]string {
    deps := make(map[string]string, len(specs))
    for _, spec := range specs {
        addDependencyHint(deps, spec)
    }
    return deps
}
```

**问题**: 参数 `root`（字符串类型）在函数体内从未被使用。所有调用方都传入了 `root` 值，但该值被忽略。

**影响**: 代码混淆，维护者可能以为 `root` 参与了某些逻辑。

**修复方向**: 移除 `root` 参数，或确认其用途后实现相应逻辑。

---

### B5. `callerWorkspace` — `PkgName` 回退为 WorkspaceID 语义错误

**文件**: `resolver/crossrepo/resolve.go:147-159`

```go
func callerWorkspace(g graph_store.Store, nodeID string, wsFn func(string) string) string {
    n := g.GetNode(nodeID)
    if n == nil {
        return ""
    }
    if n.WorkspaceID != "" {
        return n.WorkspaceID
    }
    if wsFn != nil && n.RepoPrefix != "" {
        return wsFn(n.RepoPrefix)
    }
    return n.PkgName   // ← 语义错误：包名 ≠ workspace ID
}
```

**问题**: `PkgName`（包名，如 `com.example.service`）被作为 workspace ID 回退值。包名和 workspace ID 是不同概念，在多仓库模式下会导致 workspace 边界判定错误。

**影响**: 跨仓库调用解析时，如果节点的 `WorkspaceID` 和 `RepoPrefix` 都为空，会错误地将 `PkgName` 用作 workspace 标识，导致该 repo 内的所有节点被认为属于同一个 workspace，可能错误匹配跨仓库调用。

**修复方向**: 当 `WorkspaceID` 和 `RepoPrefix` 均为空时，应返回空字符串而非 `PkgName`，让调用方做降级处理。

---

### B6. `Indexer.Close()` — 无并发关闭保护

**文件**: `indexer/indexer.go:247-268`

```go
func (idx *Indexer) Close() error {
    var errs []error
    idx.parsePoolMu.Lock()
    if idx.parsePool != nil {
        idx.parsePool.Close()
        idx.parsePool = nil
    }
    idx.parsePoolMu.Unlock()
    ...
}
```

**问题**: 
1. `Close()` 没有与 `IndexCtx` 的生命周期协调，可能在索引进行中释放资源。
2. 没有 `sync.Once` 保护，多个 goroutine 同时调用 `Close()` 可能导致 panic。

**风险**: 如果 `Close()` 在 `parsePool` 正在执行解析时被调用，`pool.Close()` 会中断正在进行的子进程，导致解析结果损坏或 panic。

**修复方向**: 使用 `sync.Once` 确保 `Close()` 只执行一次；添加 `closed` 状态标记，在 `IndexCtx` 入口处检查。

---

### B7. `NodeResolver` — `RepoPrefix` 被误用作 workspace 键

**文件**: `separser/endpointresolve/resolver.go:38-39`

```go
r.nodesByWorkspace[n.RepoPrefix] = append(r.nodesByWorkspace[n.RepoPrefix], n)
```

**问题**: 字段名 `nodesByWorkspace` 暗示按 workspace 索引，但实际键是 `RepoPrefix`（仓库前缀）。在多仓库 workspace 模式下，同一 workspace 的不同 repo 有不同的 `RepoPrefix`，导致跨 repo 的常量解析失败。

**影响**: 端点的路径常量解析（如路由前缀）在多仓库 workspace 中会找不到跨 repo 的常量定义。

**修复方向**: 按 `n.WorkspaceID` 索引，或同时保留 `RepoPrefix` 和 `WorkspaceID` 两种索引。

---

### B8. 生产代码残留调试输出

**文件**: `graph/repoutils/unresolved.go:31`

```go
fmt.Fprintf(os.Stderr, "DEBUG UnresolvedName: id=...%s... result=%q\n", id[len(id)-60:], result)
```

**问题**: 以 `DEBUG` 为前缀的调试日志输出到 stderr，属于生产环境不应出现的残留代码。

**影响**: 污染 stderr 输出，可能被调用方误解析为错误信息。

**修复方向**: 删除或替换为结构化日志（`zap.Debug`）。

---

## 二、架构缺陷

### A1. `PackageIndex` 语言覆盖不完整

**文件**: `precontext/pkgindex/packageindex.go:98-120`

**当前支持的语言**: Go, Java, Python, TypeScript/JavaScript

**系统实际支持的语言**: Go, Java, Python, TypeScript, JavaScript, Rust, PHP, Kotlin, C#, C/C++, Scala, Dart, Groovy, Ruby

**问题**: 包名索引仅覆盖 5 种语言，但代码解析器支持 10+ 种语言。`Rust`（`mod.rs`/`lib.rs`）、`C#`（`namespace`）、`PHP`（`namespace`）、`Kotlin`（`package`）、`C/C++`（`#include` 路径解析）等语言的包名/模块名未被索引，导致这些语言的 import 解析降级为 external fallback。

**影响**: 直接关联 TOFIXLIST.md 中的 P0-3 问题（本地 import 被解析为 external）。

**修复方向**: 为 Rust、C#、PHP、Kotlin 等语言实现包名提取器。

---

### A2. External fallback 优先级过高 — 吞掉本地关系

**文件**: 跨多个 resolver 包

**问题**: 当本地 import 解析失败时，resolver 直接使用 external fallback（如 `Ecosys:external` module），而不是标记为 `local_miss` 低可信边。这导致 TS/JS relative import、PHP require、Rust crate、C/C++ quoted include 等本地文件关系被误分类为 external。

**关联**: TOFIXLIST.md P0-3

**修复方向**: 
1. 建立 `fileByPath`、`filesByBase`、`filesByStem` 索引
2. external fallback 放在本地候选匹配之后
3. 本地 import 解析失败时标记 `local_miss` 低可信，不直接当 external

---

### A3. Synthetic external 边置信度通胀

**文件**: 跨多个 resolver passes

**问题**: 部分动态/不确定的 synthetic external 边使用 `ast_resolved` 作为 `Origin`，且 `Confidence` 偏高（如 0.7-0.9），与真实可靠解析混淆。造成"已可靠解析"的假象。

**关联**: TOFIXLIST.md P0-4

**修复方向**: 实现《低可信边生成设计方案.md》第一阶段策略：
- 动态/local_miss/ambiguous fallback 使用 `Confidence <= 0.4`
- `Origin = ast_inferred`
- 必带 `speculative=true` 和 `resolver_reason` 元数据

---

### A4. `contains`/`imports` 语义重复

**问题**: 当前存在 `contains -> external module` 和 `imports -> external module` 同时出现的情况。`contains` 语义上应表示"文件包含 import 声明节点"，`imports` 表示"import 指向目标文件/模块"，但 resolver 重写 import target 时可能把 `contains` 也同步指向 external module。

**关联**: TOFIXLIST.md P1-4

---

### A5. `enrich/modulelink/matchLongestPrefix` 性能瓶颈

**文件**: `enrich/modulelink/imports.go:76-83`

```go
func matchLongestPrefix(importPath string, candidates []string) string {
    for _, candidate := range candidates {
        if importPath == candidate || strings.HasPrefix(importPath, candidate+"/") {
            return candidate
        }
    }
    return ""
}
```

**问题**: 对每个 import 节点遍历所有候选路径，复杂度 O(n*m)。如果仓库有大量 `package.json`/`go.mod` 依赖（数百到数千个），此函数会成为热点。

**影响**: 大仓库索引时，Phase2 的 import 链接阶段可能成为性能瓶颈。

**修复方向**: 使用前缀树（trie）或排序后二分查找优化。

---

### A6. `Contract` 注册表每次重建 — 大图额外开销

**文件**: `resolver/contracts/` 相关文件

**问题**: Phase3 契约匹配从 `KindContract` 节点重建注册表，而非维护长期状态。这简化了多仓库一致性，但每次重建需要遍历全图所有 `KindContract` 节点，对大型图（百万级节点）有额外开销。

**权衡**: 当前设计优先正确性，后续可按需引入增量重建或缓存。

---

## 三、功能缺失

### F1. 本地 import 解析为 external（P0-3）

**优先级**: **P0**

**现状**: 部分本地 import/include/use 被解析成 `Ecosys:external` module，而不是本地 `KindFile` 节点。

**典型场景**:
- TS/JS `./common/VulnChild`、`./cmd_exec/InterfaceImpl`
- PHP `require_once __DIR__ . '/cmd_exec/InterfaceImpl.php'`
- Rust `crate::common::vuln_child::VulnChild`
- C/C++ quoted include `common/vuln_child.h`

**影响**: 报告虽然 `unresolved=0`，但本地文件关系被错误归类为 external，属于 resolved 质量失真。

---

### F2. 低可信 synthetic 边分层（P0-4）

**优先级**: **P0**

**现状**: 动态/不确定 synthetic external 边用较高 confidence 和 `ast_resolved`，与真实可靠解析混淆。

**影响**: 调用链、安全链路和报告误以为这些关系已被可靠解析。

---

### F3. 多候选关系记录（P1-5）

**优先级**: **P1**

**现状**: basename include、全局同名符号、动态 receiver 等场景存在多候选时，要么不解析，要么误绑，要么 external fallback，无法向查询侧展示候选集。

**需求**: 在边 Meta 中记录候选节点 ID、候选数量、候选来源。

---

### F4. 查询侧 confidence/speculative 过滤（P2-3）

**优先级**: **P2**

**现状**: confidence 主要用于写入、去重、测试和报告，查询侧尚未形成统一过滤能力。

**需求**: 查询 API 支持 `min_confidence`、`include_speculative`、`only_precise`。

---

### F5. 未支持语言（P2-4）

**优先级**: **P2**

**现状**: `dart`、`groovy`、`ruby`、`scala` 当前仍为 unsupported，在测试矩阵中显式标记但未实现 extractor。

---

## 四、各语言 Synthetic External 边分布

| 语言 | 数量 | 主要来源 |
|------|:----:|---------|
| C | 19 | quoted include、动态 reads、arg_of |
| C++ | 21 | header include、arg_of |
| C# | 26 | System imports、generated obj 文件 imports、arg_of |
| Go | 5 | stdlib imports、arg_of、composes |
| Java | 29 | imports、annotation、arg_of、部分继承/实现 external fallback |
| JavaScript | 11 | relative imports、arg_of |
| Kotlin | 15 | reads、arg_of、imports |
| PHP | 14 | require/include fallback |
| Python | 4 | stdlib imports、arg_of |
| Rust | 20 | crate/use imports、reads、arg_of |
| TypeScript | 18 | relative imports、arg_of |

---

## 五、修复优先级建议

| 优先级 | 问题 | 影响范围 | 预估工作量 |
|--------|------|----------|-----------|
| **P0** | B2: 隐藏目录根被跳过 | 项目边界扫描 | 1行 |
| **P0** | B8: 调试输出残留 | 生产输出 | 1行 |
| **P0** | F1: 本地 import 被解析为 external | 全部语言解析质量 | 2-3周 |
| **P0** | F2: 低可信 synthetic 边分层 | 解析质量可信度 | 1-2周 |
| **P1** | A2: External fallback 优先级 | 全部语言解析质量 | 1-2周 |
| **P1** | A3: 置信度通胀 | 解析质量可信度 | 1周 |
| **P1** | B1: Python 包名检测 | Python 解析 | 1天 |
| **P1** | A1: PackageIndex 语言覆盖 | Rust/C#/PHP/Kotlin | 1周 |
| **P1** | B5: PkgName 回退语义错误 | 跨仓库解析 | 半天 |
| **P1** | B7: RepoPrefix 误用作 workspace | 端点常量解析 | 半天 |
| **P1** | F3: 多候选记录 | 查询质量 | 1周 |
| **P1** | A4: contains/imports 语义 | 图遍历 | 3天 |
| **P2** | B3: 锁约定脆弱 | 正确性 | 1天 |
| **P2** | B4: 死参数 | 代码整洁 | 1行 |
| **P2** | B6: Close 并发保护 | 稳定性 | 1天 |
| **P2** | A5: matchLongestPrefix 性能 | 大仓库性能 | 2天 |
| **P2** | F4: 查询侧过滤 | 查询能力 | 1周 |
| **P2** | F5: 未支持语言 | 覆盖完整度 | 2-4周 |
| **P3** | A6: 契约注册表重建开销 | 大图性能 | 优化项 |
