# entrypoints 包缺陷清单

## 概述

`entrypoints` 负责检测框架入口点（被框架运行时调用、非业务代码直接调用的符号/文件），防止死代码分析误判。支持 Alembic / Next.js / ASP.NET / Spring-JAX-RS 四种框架。

调用点：`indexer3/phase1.go:147`，在单文件 AST 解析后立刻执行。

---

## BUG-001：违反开闭原则——每加框架改 Detect 主函数 (高)

**位置**：`entrypoints.go:24-37`

**现象**：`Detect` 函数内部硬编码 `switch lang` 分派，每新增一个框架必须修改主函数。

```go
func Detect(relPath, lang string, nodes []*basetypes.Node, edges []*basetypes.Edge) int {
    switch lang {
    case "python":
        return detectAlembic(nodes)
    case "typescript", "javascript":
        return detectNextJS(slashed, nodes)
    case "csharp":
        return detectASPNet(slashed, nodes)
    case "java":
        return detectJava(nodes, edges)
    }
    return 0
}
```

**影响**：
- 扩展需改动已有代码，回归风险高
- 无法支持第三方/插件式注册

**建议**：改为注册表模式：

```go
type Detector interface {
    Detect(relPath string, nodes []*basetypes.Node, edges []*basetypes.Edge) int
    Supports(lang string) bool
}

var registry []Detector

func Register(d Detector) { registry = append(registry, d) }

func Detect(relPath, lang string, nodes []*basetypes.Node, edges []*basetypes.Edge) int {
    var total int
    for _, d := range registry {
        if d.Supports(lang) {
            total += d.Detect(relPath, nodes, edges)
        }
    }
    return total
}
```

---

## BUG-002：缺少单元测试 (高)

**位置**：整个包

**现象**：无 `_test.go` 文件。

**影响**：
- 违反 AGENTS.md 强制红线："每个提取器模块必须配套 `_test.go` 单元测试文件"
- 所有检测逻辑零覆盖，回归无保障

**建议**：补充表驱动测试，覆盖各框架的正常匹配、边界值、误匹配场景。

---

## BUG-003：detectAlembic 假阳性风险 (中)

**位置**：`entrypoints.go:51-73`

**现象**：仅检查同文件是否存在名为 `upgrade` / `downgrade` 的函数，不检查函数层级和文件路径。

```go
case n.Kind == basetypes.KindFunction && n.Name == "upgrade":
    hasUpgrade = true
```

**影响**：
- 业务代码中嵌套函数恰好叫 `upgrade` / `downgrade` 时误判
- 非 Alembic 的 `.py` 文件（如测试工具脚本）被标记为 `alembic:migration`

**建议**：
- 增加文件路径检查（如 `migrations/` 或 `alembic/` 目录）
- 检查函数所在层级（仅模块级函数才算）

---

## BUG-004：detectNextJS 路径匹配偶然正确 (中)

**位置**：`entrypoints.go:108-113`

**现象**：`slices.Contains(segs, "api")` 对路径中任意段匹配 `api` 都命中。

```go
case slices.Contains(segs, "pages"):
    if slices.Contains(segs, "api") {
        kind = "nextjs:api"
    }
```

**影响**：
- `pages/api/foo/bar.ts` ✅ 合法命中
- `pages/users/api.ts` ❌ 不应命中，但因 `base = "api"` 不在 `nextAppSpecialFiles` 中而碰巧不命中——**偶然正确**
- `pages/api-docs/guide.ts` ❌ 不应命中，但 `slices.Contains(segs, "api")` 为 false（因为段名是 `api-docs` 不是 `api`），也碰巧正确

**建议**：改为精确段位置检查：

```go
// pages/api/... → api 路由
if len(segs) >= 2 && segs[0] == "pages" && segs[1] == "api" {
    kind = "nextjs:api"
}
```

---

## BUG-005：detectASPNet 仅凭文件名判定，可靠性低 (中)

**位置**：`entrypoints.go:133-152`

**现象**：只检查文件名是否为 `Program.cs` / `Startup.cs`，不验证文件内容。

```go
switch path.Base(relPath) {
case "Program.cs", "Startup.cs":
default:
    return 0
}
```

**影响**：
- 控制台应用的 `Program.cs` 被误标为 `aspnet:host`
- .NET 6+ minimal hosting model 只有 `Program.cs`，`Startup.cs` 已过时

**建议**：
- 增加内容检查（如是否包含 `IHostBuilder` / `WebApplication`）
- 或结合 `contracts4/cfgscan` 的 ASP.NET 检测结果

---

## BUG-006：detectJava 硬编码 annotation 节点 ID 前缀 (中)

**位置**：`entrypoints.go:154, 200-202`

**现象**：直接依赖 parser 内部 annotation 节点的 ID 格式。

```go
const javaAnnoPrefix = "annotation::java::"

name, ok := strings.CutPrefix(e.To, javaAnnoPrefix)
```

**影响**：
- parser 改变 annotation ID 生成规则时**静默失效**——不报错，只是不再匹配
- 无法通过编译期检查发现问题

**建议**：
- 将 annotation 前缀常量移到 `basetypes` 作为公开常量
- 或通过 `Edge.Meta` 中的结构化字段读取 annotation 名称，而非解析节点 ID

---

## BUG-007：stamp 幂等性问题 (中)

**位置**：`entrypoints.go:39-45`

**现象**：重复调用会静默覆盖之前的 `MetaEntryKind`，不检查节点是否已被标记。

```go
func stamp(n *basetypes.Node, kind string) {
    if n.Meta == nil {
        n.Meta = map[string]any{}
    }
    n.Meta[MetaEntryPoint] = true
    n.Meta[MetaEntryKind] = kind
}
```

**影响**：
- 同一节点被多个框架检测命中时，后执行的覆盖先执行的
- 无法保留多重身份（如一个方法既是 `@Test` 又是 `@BeforeEach`）

**建议**：
- 增加已存在检查，或改为追加到切片
- 或让 `stamp` 返回 bool 表示是否实际写入

---

## BUG-008：常量命名过于通用，易冲突 (低)

**位置**：`entrypoints.go:18-21`

**现象**：

```go
const (
    MetaEntryPoint = "entry_point"
    MetaEntryKind  = "entry_point_kind"
)
```

**影响**：`entry_point` 这种通用名称极易与其他包的 Meta key 冲突。

**建议**：改为带命名空间的名称：

```go
const (
    MetaEntryPoint = "framework_entry_point"
    MetaEntryKind  = "framework_entry_point_kind"
)
```

---

## BUG-009：返回值被调用方丢弃 (低)

**位置**：`indexer3/phase1.go:147`

**现象**：

```go
entrypoints.Detect(relPath, lang, result.Nodes, result.Edges)
```

返回值被丢弃，计数累加失去意义。

**影响**：
- 调试/日志/监控无法利用检测计数
- 无法判断是否有节点被标记

**建议**：调用方记录日志或累计计数。

---

## BUG-010：单文件聚合 4 个不相关框架 (低)

**位置**：`entrypoints.go` 全文

**现象**：239 行单文件包含 4 种完全不同的框架检测逻辑，各检测器内部模式不统一：

| 检测器 | 策略 | 遍历方式 |
|--------|------|----------|
| `detectAlembic` | 名称匹配 | 两遍遍历 |
| `detectNextJS` | 路径+文件名 | 一遍遍历 |
| `detectASPNet` | 文件名+方法名 | 一遍遍历 |
| `detectJava` | 注解边+名称 | 先建索引再遍历 |

**影响**：可读性差，维护困难。

**建议**：按框架拆分为独立文件：

```
entrypoints/
├── registry.go      — 注册表 + Detect 入口
├── alembic.go       — Alembic 检测
├── nextjs.go        — NextJS 检测
├── aspnet.go        — ASP.NET 检测
├── spring.go        — Spring/JAX-RS 检测
└── entrypoints_test.go — 单元测试
```

---

## 汇总

| ID | 严重度 | 缺陷 | 影响 |
|:--:|:------:|------|------|
| BUG-001 | 🔴 高 | 违反开闭原则 | 扩展需改主函数，回归风险高 |
| BUG-002 | 🔴 高 | 缺少单元测试 | 强制红线违规 |
| BUG-003 | 🟡 中 | detectAlembic 假阳性 | 业务函数被误标为框架入口 |
| BUG-004 | 🟡 中 | detectNextJS 路径匹配偶然正确 | 逻辑脆弱，路径变化时可能误判 |
| BUG-005 | 🟡 中 | detectASPNet 仅凭文件名 | 控制台应用误标为 ASP.NET |
| BUG-006 | 🟡 中 | detectJava 硬编码 ID 前缀 | parser 升级时静默失效 |
| BUG-007 | 🟡 中 | stamp 幂等性 | 重复调用覆盖信息 |
| BUG-008 | 🟢 低 | 常量命名冲突风险 | Meta key 覆盖 |
| BUG-009 | 🟢 低 | 返回值被丢弃 | 调试/监控无数据 |
| BUG-010 | 🟢 低 | 单文件聚合 | 可读性差 |
