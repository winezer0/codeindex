# internal/cfg 包分析报告

## 1. 概述

`cfg` 包实现了**过程内控制流图（Intra-Procedural Control-Flow Graph）构建**和 **GEN/KILL 到达定义分析（Reaching Definitions）**。设计为查询时按需构建，不在索引时运行，不触碰全局图。

核心能力：给定一个函数的源码，构建基本块+边的 CFG，并计算每个变量在每个语句处的 def→use 链。

## 2. 文件结构

| 文件 | 行数 | 职责 |
|------|------|------|
| `cfg.go` | 279 | 核心类型定义、`Build()` 入口、`findFuncRoot`、`dedent`、`StatementAt` |
| `builder.go` | 567 | CFG 构建器：基本块创建、边管理、if/loop/jump/try 构建 |
| `reaching.go` | 236 | 到达定义分析：bitset 实现、GEN/KILL fixpoint、def→use 链 |
| `defuse.go` | 224 | Def/Use 提取：AST 走访、赋值识别、嵌套函数不透明 |
| `lang.go` | 1287 | 7 种语言的 langSpec + dispatch 函数 |
| `mermaid.go` | 88 | Mermaid 流程图可视化 |
| `cfg_test.go` | 716 | 构建 + 到达定义测试 |
| `lang_test.go` | 898 | 多语言测试 |

## 3. 核心类型

```go
// CFG — 函数级控制流图
type CFG struct {
    FuncName string
    Language string
    Entry    int          // 入口块 ID（参数定义）
    Exit     int          // 出口块 ID（空汇点）
    Blocks   []*Block     // 基本块列表
    Edges    []Edge       // 标注边列表
    Stmts    []*Statement // 所有语句（跨块扁平）
}

// Block — 基本块
type Block struct {
    ID    int
    Label string        // "entry", "exit", "body", "loop_header", "case", ...
    Stmts []*Statement
}

// Edge — 标注控制流边
type Edge struct {
    From  int
    To    int
    Label EdgeLabel     // seq/true/false/loop_back/break/continue/return/case/exception/finally
}

// Statement — 可执行语句
type Statement struct {
    Index     int      // 全局唯一索引
    Block     int      // 所属基本块
    StartLine int      // 文件绝对行号
    EndLine   int
    Text      string   // 首行文本（截断 120 字符）
    Kind      string   // "param"/"cond"/"loop"/"break"/"continue"/"return"/"throw"/"catch"/"defer"/"case"/""
    Defs      []string // 该语句定义的变量名
    Uses      []string // 该语句读取的变量名
}
```

## 4. 构建流程 (`Build`)

```
Build(src, language, opts)
│
├── specFor(language) → langSpec  // 查找语言配置
├── dedent(src)                   // Python 缩进敏感代码去缩进
├── parser.ParseFile(src, grammar) // tree-sitter 解析
├── findFuncRoot(root, spec)       // BFS 找第一个函数节点
│   └── classWrap 重试：Java/JS/TS 方法包裹在 synthetic class 中
│
├── newBlock("entry") + newBlock("exit")
├── 参数 → entry 块的合成参数语句
├── bodyOf(fn) → 找函数体
└── buildStmt(body) → 递归构建 CFG
    ├── spec.dispatch(b, n) → 语言特定控制构造
    └── leaf(n, "") → 叶子语句
```

## 5. 语言支持 (`lang.go`)

### 5.1 langSpec 结构

每种语言通过 `langSpec` 配置驱动 CFG 构建和 def/use 提取：

```go
type langSpec struct {
    name            string                // 语言名
    grammar         func() Language        // tree-sitter 语法
    classWrap       bool                  // 需要 class 包装重试
    dedent          bool                  // 需要去缩进（Python）
    funcKinds       map[string]bool       // 函数节点类型
    dispatch        func(b, n) bool       // 控制构造分发
    identKinds      map[string]bool       // 标识符节点类型
    assigns         map[string]assignRule // 赋值节点规则
    updates         map[string]updateRule // 自增/自减节点规则
    skipFields      map[string]map[string]bool // 跳过的字段
    skipKinds       map[string]bool       // 跳过的节点类型
    nestedFuncs     map[string]bool       // 嵌套函数（不透明）
    patternContainers map[string]bool     // 模式解构容器
    paramSkipFields map[string]bool       // 参数中跳过的字段
    paramSkipKinds  map[string]bool       // 参数中跳过的类型
}
```

### 5.2 支持的 7 种语言

| 语言 | classWrap | dedent | 特殊处理 |
|------|-----------|--------|----------|
| **Go** | ✗ | ✗ | defer/go 标记、select、fallthrough、labeled break/continue、type switch |
| **Python** | ✗ | ✓ | elif 链、for-while-else、try/except/finally、match/case、dedent |
| **JavaScript** | ✓ | ✗ | do-while、for-in/of、switch fallthrough、arrow rules |
| **TypeScript** | ✓ | ✗ | 同 JS + 类型注解跳过 |
| **TSX** | ✓ | ✗ | 同 TS |
| **Java** | ✓ | ✗ | enhanced-for、try-with-resources、arrow switch、synchronized |
| **Rust** | ✗ | ✗ | match guard、if-let、loop/break/continue 表达式、labeled loops |
| **Ruby** | ✗ | ✗ | rescue/ensure、block call（建模为循环）、unless 修饰符 |

### 5.3 控制构造覆盖

| 构造 | Go | Py | JS/TS | Java | Rust | Ruby |
|------|----|----|-------|------|------|------|
| if/else | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| elif 链 | — | ✓ | — | — | — | ✓ |
| for 循环 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| while 循环 | — | ✓ | ✓ | ✓ | ✓ | — |
| do-while | — | — | ✓ | ✓ | — | — |
| 无限循环 | ✓ | — | — | — | ✓ | — |
| for-in/of | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| switch/case | ✓ | — | ✓ | ✓ | — | ✓ |
| match/case | — | ✓ | — | — | ✓ | — |
| try/catch/finally | — | ✓ | ✓ | ✓ | — | ✓ |
| break (labeled) | ✓ | — | ✓ | ✓ | ✓ | ✓ |
| continue (labeled) | ✓ | — | ✓ | ✓ | ✓ | — |
| return | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| throw/raise | — | ✓ | ✓ | ✓ | — | ✓ |
| fallthrough | ✓ | — | ✓ | — | — | — |
| defer/ensure | ✓ | — | — | — | — | ✓ |

## 6. 构建器 (`builder.go`)

### 6.1 基本块与边管理

- `newBlock(label)`: 分配递增 ID，追加到 CFG.Blocks
- `edge(from, to, label)`: 去重（`edgeSeen` map）后追加到 CFG.Edges
- `moveTo(bl)`: 连接 cur→bl 的 seq 边，然后 cur = bl
- `ensureCur()`: cur == nil 时创建 "unreachable" 块

### 6.2 Break/Continue 帧栈

```go
type frame struct {
    label      string   // 标签（labeled break/continue）
    continueTo *Block   // continue 目标
    breakTo    *Block   // break 目标
    isLoop     bool     // 是循环还是 switch
}
```

- `pushFrame` / `popFrame`: 循环/switch 进入时压栈，退出时弹栈
- `findFrame(label, needContinue)`: 从栈顶向下搜索匹配帧
- break 跳到 `breakTo`，continue 跳到 `continueTo`
- switch 帧只有 `breakTo`（无 `continueTo`），所以 continue 穿透 switch 到外层循环

### 6.3 控制构造建模

#### if/else 钻石

```
        [cond] ← head
       /      \
   [then]    [else]
       \      /
        [if_end] ← after
```

#### 循环

```
[init] → [loop_header] --true--> [loop_body] --seq--> [loop_update] --loop_back-->
            |                                                            ↑
            +--false--> [loop_end]                                       |
                         ↑                                               |
                    [loop_body] ──────────────────────────────────────────┘
```

**postTest (do-while)**: body → header → true/false 分支

**Python for-else**: 正常退出（False）走 else 块再 join；break 走独立 join 块跳过 else

#### try/catch/finally

```
[try] → [try_body] → region blocks → [try_end] → [finally] → [after]
  |         |              |
  +---------+--exception-->[handler] --finally--> [finally]
```

保护区域内的每个块都有 exception 边到每个 handler（保守 may-throw 模型）。

#### switch (Go)

- 每个 case 从 head 走 case 边
- fallthrough 通过 `pendingFallthrough` 串联 case 块
- 有 default 时不发 false 边
- push break-only frame（不含 continueTo）

#### switch (JS/Java)

- C-style fallthrough：连续 case 通过 seq 边串联
- Java arrow rule (`case 1 -> ...`)：不 fallthrough，直连 switch_end

## 7. Def/Use 提取 (`defuse.go`)

### 7.1 核心逻辑

`extractDefUse(spec, src, node, asDef)` 遍历语句子树，按源码顺序收集变量名：

| 节点类型 | 处理方式 |
|----------|----------|
| `identKinds` 中的标识符 | asDef=true → Defs, asDef=false → Uses |
| `assigns` 中的赋值 | LHS → Defs（+augmented 时也 → Uses）, RHS → Uses |
| `updates` 中的自增/自减 | 目标 → Defs + Uses |
| `nestedFuncs` 中的嵌套函数 | 不透明，仅绑定名称 → Defs |
| `skipKinds` 中的类型 | 跳过 |
| 其他 | 递归子节点 |

### 7.2 赋值规则

```go
type assignRule struct {
    lhsField string   // LHS 字段名（"left"/"name"/"pattern"）
    mode     assignMode
}
```

| 模式 | 语义 | 适用场景 |
|------|------|----------|
| `augNever` | 纯赋值，LHS 仅 Defs | `:=`, `=`, `let`, `var`, `const` |
| `augAlways` | 增强赋值，LHS 也是 Uses | Python `+=`/`-=`, Rust `+=`, JS `+=` |
| `augIfOp` | 运算符非 `=` 时才当增强赋值 | Go `=` vs `+=` |

### 7.3 模式解构

`patternContainers` 中的节点（Python tuple_pattern, JS array_pattern, Rust tuple_struct_pattern 等）递归 walkLHS，提取捕获变量。

### 7.4 嵌套函数不透明

闭包/lambda 内部的赋值和读取**不归因于外层函数**。命名嵌套定义（如 `def inner`）绑定外层名称。

## 8. 到达定义分析 (`reaching.go`)

### 8.1 算法

经典 GEN/KILL 单调不动点迭代：

```
IN[b]  = ∪ OUT[p]  for p ∈ preds(b)
OUT[b] = GEN[b] ∪ (IN[b] − KILL[b])
```

### 8.2 实现细节

1. **定义编号**: 每个 (stmt, variable) 对分配一个唯一 bit ID
2. **GEN/KILL 计算**: 遍历块内语句
    - KILL[v] = 该变量所有定义位
    - GEN[v] = 块中该变量最后一次定义位
3. **Worklist 迭代**: 初始化所有块为 GEN，迭代至不动点
4. **语句粒度回放**: 逐块逐语句追踪 live set，为每个 use 生成 `UseChain`

### 8.3 Bitset 实现

```go
type bitset []uint64

func (s bitset) set(i int)         // 置位
func (s bitset) get(i int) bool    // 查位
func (s bitset) or(o bitset)       // 并集
func (s bitset) andNot(o bitset)   // 差集（KILL）
func (s bitset) clone() bitset     // 复制
func (s bitset) equal(o bitset)    // 相等判断
func (s bitset) ids() []int        // 枚举所有置位
```

### 8.4 输出

```go
type ReachingResult struct {
    Defs   []Definition   // 所有定义 (ID, Stmt, Var)
    Chains []UseChain     // 语句粒度 def→use 链
    In     [][]int        // 每块的 IN 集（定义 ID 列表）
    Out    [][]int        // 每块的 OUT 集
}
```

### 8.5 `StatementAt(line, definedVar)`

供 dataflow 精化层调用：找到覆盖指定行且定义指定变量的最紧语句。

## 9. Mermaid 可视化 (`mermaid.go`)

`CFG.Mermaid()` 输出 Mermaid flowchart：
- Entry/Exit 使用 stadium 形状
- 每个块列出语句（最多 8 条，超出显示 `… +N more`）
- 顺序边无标注，其他边标注标签
- 特殊字符转义（`"`, `<`, `>`, `{`, `}`, `[`, `]`, `|`）

## 10. 测试覆盖

### 10.1 CFG 构建测试

| 测试 | 场景 |
|------|------|
| `TestBuildGoIfElseDiamond` | if/else 钻石、条件边、join 块 |
| `TestBuildGoLoopBreakContinue` | for + break + continue、update 块、def/use |
| `TestBuildGoSwitchFallthrough` | switch + fallthrough、case 边、default |
| `TestBuildGoLabeledBreak` | labeled break 跳出外层循环 |
| `TestBuildGoDeferNoted` | defer 标记但不分裂块 |
| `TestBuildGoInfiniteLoop` | `for {}` 无限循环 |
| `TestBuildGoSelectBreakExitsSelect` | select 中 break 退出 select 而非外层循环 |
| `TestBuildGoLabeledSwitchBreak` | labeled switch break |
| `TestBuildGoTypeSwitchAliasDefines` | `switch v := x.(type)` 定义 v |
| `TestUnsupportedLanguage` | 不支持语言报错 |
| `TestNoFunctionInSource` | 无函数定义报错 |

### 10.2 到达定义测试

| 测试 | 场景 |
|------|------|
| `TestReachingRedefinitionKills` | 重定义杀死旧定义 |
| `TestReachingBranchMergeUnion` | 分支合并 union |
| `TestReachingOneArmedIfKeepsBoth` | 单臂 if 保留两个定义 |
| `TestReachingLoopCarried` | 循环携带定义 |
| `TestReachingParamsReachUses` | 参数定义到达使用 |
| `TestReachingGlobalsHaveNoChain` | 全局变量无链 |
| `TestReachingEarlyReturnIsolation` | 提前 return 隔离 |
| `TestReachingStatementGranularity` | 语句粒度链 |
| `TestClosureOpaque` | 闭包不透明 |

### 10.3 多语言测试

每种语言至少覆盖：if/elif/else、循环、switch/match、try/catch、labeled break、嵌套构造。

`TestNestedShapesAllLanguages`: 7 种语言统一跑 if-in-loop-in-if 嵌套，验证图连通性和 def→use 链。

## 11. 能力与局限

### 11.1 已实现

| 能力 | 状态 |
|------|------|
| 7 种语言 CFG 构建 | ✅ |
| 基本块 + 标注边 | ✅ 10 种边标签 |
| 参数作为 entry 块定义 | ✅ |
| 嵌套函数不透明 | ✅ |
| 模式解构 def/use | ✅ Python/JS/Rust |
| 增强赋值 def+use | ✅ |
| labeled break/continue | ✅ |
| fallthrough (Go/JS) | ✅ |
| try/catch/finally 异常边 | ✅ 保守 may-throw |
| Python for-else | ✅ break 跳过 else |
| Python match/case 捕获 | ✅ |
| Rust match guard | ✅ guard 不是定义 |
| Python dedent | ✅ |
| Java class wrap | ✅ |
| GEN/KILL 到达定义 | ✅ bitset 加速 |
| 语句粒度 def→use 链 | ✅ |
| Mermaid 可视化 | ✅ |
| LineOffset 偏移 | ✅ |

### 11.2 未实现 / 局限

| 局限 | 说明 |
|------|------|
| **仅 7 种语言** | C/C++、Swift、Kotlin、PHP 等未支持 |
| **过程间分析** | 不分析函数调用的跨函数数据流 |
| **指针/别名** | 不追踪指针指向和别名关系 |
| **条件分支敏感** | 不区分 if true/false 分支的路径条件 |
| **循环展开** | 不建模循环迭代次数 |
| **数据流** | 仅做 def→use 链，不做完整的数据流分析（见 `dataflow` 包） |
| **ssa** | 未转为 SSA 形式 |
| **interprocedural** | 不做过程间调用图 |
| **异常精确模型** | 当前为保守 may-throw（保护区域所有块→所有 handler） |
| **闭包捕获** | 不追踪闭包对外层变量的捕获关系 |
| **并发** | 不建模 goroutine/channel（标记 `go` 但不特殊处理） |

## 12. 总结

`cfg` 包是 gortex 数据流分析的**基础设施层**，实现了：

- **CFG 构建**: 基于 tree-sitter 的 7 种语言控制流图，覆盖 if/loop/switch/try/break/continue/return 等所有主要控制构造
- **Def/Use 提取**: AST 驱动的变量定义/使用识别，支持赋值、增强赋值、模式解构、for-in 头部
- **到达定义分析**: 经典 GEN/KILL 不动点，bitset 加速，输出语句粒度 def→use 链

作为 `dataflow` 包的 CFG 精化层后端，它为数据流分析提供了**过程内语句级的定义到达信息**——能验证 "变量 x 的定义是否真的能到达使用点"，从而区分真正的数据流和过期边。
