# internal/astquery 包分析报告 — AST 查询与 SAST 规则

## 一、功能定位

`internal/astquery` 是 Gortex 的 **结构化代码搜索引擎**。它基于 tree-sitter 实现，支持两种使用模式：

| 模式 | 说明 | 适用场景 |
|------|------|---------|
| **Named Detector（命名检测器）** | 使用预定义的安全/质量规则 | SAST 扫描、代码审计 |
| **Raw Pattern（原始模式）** | 用户自定义 tree-sitter S-expression 查询 | 灵活的代码模式匹配 |

核心价值：将 AST 级别的结构化搜索暴露为 MCP 工具，使 Agent 能够进行精确的代码模式匹配和安全漏洞检测。

## 二、核心数据结构

### 2.1 Detector（检测器定义）

```go
type Detector struct {
    Name        string              // 检测器名称（kebab-case）
    Description string              // 描述（面向 Agent）
    Severity    string              // 严重程度：error/warning/info
    Category    string              // 类别：sast/hygiene/correctness/performance
    CWE         string              // MITRE CWE ID（如 "CWE-89"）
    OWASP       string              // OWASP Top 10 类别（如 "A03:2021-Injection"）
    Tags        []string            // 标签：injection, crypto, deserialization 等
    References  []string            // 参考链接（CWE、Bandit ID 等）
    Languages   map[string]string   // 语言 → tree-sitter S-expression 模式
    ExcludeTests bool               // 是否排除测试文件
    PostFilter  func(parser.QueryResult, []byte) bool // 二次过滤函数
}
```

### 2.2 Match（匹配结果）

```go
type Match struct {
    File       string            // 文件路径（图相对路径）
    Line       int               // 起始行（1-based）
    EndLine    int               // 结束行
    Column     int               // 起始列（0-based）
    EndCol     int               // 结束列
    SymbolID   string            // 所在符号的图 ID（可选）
    SymbolName string            // 符号名称（可选）
    Detector   string            // 检测器名称
    Severity   string            // 严重程度
    Language   string            // 语言
    Text       string            // 匹配文本
    Captures   map[string]string // 捕获组（命名捕获）
}
```

### 2.3 Options（执行选项）

```go
type Options struct {
    Pattern      string          // 原始 tree-sitter 模式
    Detector     string          // 检测器名称（与 Pattern 互斥）
    Language     string          // 语言过滤
    Targets      []Target        // 目标文件列表
    SymbolLookup SymbolLookup    // 符号解析器（可选）
    Resolver     LanguageResolver // 语言绑定解析器
    Limit        int             // 结果数量限制
    MaxMatchText int             // 匹配文本最大长度
    ExcludeTests bool            // 是否排除测试文件
    Concurrency  int             // 并发数
}
```

## 三、实现原理

### 3.1 整体架构

```
┌─────────────────────────────────────────────────────────────────────┐
│                      检测器注册层                                   │
│  init() → RegisterDetector() → detectorRegistry                     │
│  ├─ 内置检测器（detectors.go）                                      │
│  └─ 按语言分类的规则（rules_sast_go.go, rules_sast_python.go, ...）  │
└─────────────────────────────┬───────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────────┐
│                      执行引擎层（engine.go）                         │
│  Run() → buildPlan() → runTarget() → runBytes()                     │
│  ├─ 编译阶段：每个（pattern, language）对编译一次                    │
│  ├─ 执行阶段：并行遍历目标文件，执行 tree-sitter 查询                 │
│  └─ 后处理阶段：符号丰富、PostFilter、结果排序                        │
└─────────────────────────────┬───────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────────┐
│                      tree-sitter 层                                 │
│  parser.ParseFile() → parser.RunPrepared() → parser.QueryResult     │
│  └─ 使用 internal/parser 的 tree-sitter 绑定                        │
└─────────────────────────────────────────────────────────────────────┘
```

### 3.2 检测器注册机制

检测器在包初始化时注册到全局注册表：

```go
func init() {
    RegisterDetector(detectorSQLStringConcat())
    RegisterDetector(detectorWeakCrypto())
    RegisterDetector(detectorHardcodedSecret())
    // ... 更多检测器
}
```

**注册表是线程安全的**：使用 `sync.RWMutex` 保护，支持运行时动态注册（用于测试或下游扩展）。

### 3.3 执行计划构建

`buildPlan()` 根据配置构建执行计划：

```go
func buildPlan(opts Options) (*plan, error) {
    p := &plan{queries: make(map[string]*parser.PreparedQuery)}
    
    if opts.Detector != "" {
        // Detector 模式：从注册表获取检测器
        d, ok := lookupDetector(opts.Detector)
        // 过滤目标（语言匹配、排除测试）
        // 编译每个语言的查询
        q, err := parser.NewPreparedQuery(pat, tsLang)
        p.queries[lang] = q
    } else {
        // Raw pattern 模式：编译单一模式
        q, err := parser.NewPreparedQuery(opts.Pattern, tsLang)
        p.queries[lang] = q
    }
    return p, nil
}
```

**编译策略**：每个（pattern, language）对只编译一次，避免重复的 CGO 调用开销。

### 3.4 并行执行引擎

`Run()` 方法使用 worker pool 模式并行处理目标文件：

```go
func Run(ctx context.Context, opts Options) (Result, error) {
    // 构建计划
    plan, err := buildPlan(opts)
    
    // 启动 worker goroutines
    jobs := make(chan Target, len(plan.targets))
    results := make(chan []Match, opts.Concurrency)
    
    for i := 0; i < opts.Concurrency; i++ {
        go func() {
            for t := range jobs {
                m, e := plan.runTarget(ctx, t, opts)
                // ...
            }
        }()
    }
    
    // 分发任务并等待完成
    go func() {
        for _, t := range plan.targets {
            jobs <- t
        }
        close(jobs)
        wg.Wait()
        close(results)
    }()
    
    // 聚合结果
    for batch := range results {
        out.Matches = append(out.Matches, batch...)
    }
    
    // 排序确保确定性
    sort.Slice(out.Matches, func(i, j int) bool {
        if out.Matches[i].File != out.Matches[j].File {
            return out.Matches[i].File < out.Matches[j].File
        }
        return out.Matches[i].Line < out.Matches[j].Line
    })
    return out, nil
}
```

### 3.5 单个目标执行

`runBytes()` 执行单个文件的查询：

```go
func (p *plan) runBytes(_ context.Context, t Target, opts Options, src []byte) ([]Match, error) {
    // 1. 获取预编译查询
    q := p.queries[t.Language]
    
    // 2. 解析源码为 AST
    tree, err := parser.ParseFile(src, tsLang)
    
    // 3. 执行查询
    hits := parser.RunPrepared(q, tree.RootNode(), src)
    
    // 4. 处理每个匹配
    for _, h := range hits {
        // 选择锚点（优先 @match 捕获，否则选最长的）
        anchor := pickAnchor(h.Captures)
        
        // 应用 PostFilter（如果有）
        if p.detector.PostFilter != nil && !p.detector.PostFilter(h, src) {
            continue
        }
        
        // 丰富符号信息（如果 SymbolLookup 提供）
        if opts.SymbolLookup != nil {
            m.SymbolID, m.SymbolName = opts.SymbolLookup(t.GraphPath, m.Line)
        }
    }
}
```

### 3.6 锚点选择策略

`pickAnchor()` 决定哪个捕获组作为匹配的代表：

```go
func pickAnchor(caps map[string]*parser.CapturedNode) *parser.CapturedNode {
    // 优先选择显式的 @match 捕获
    if m, ok := caps["match"]; ok {
        return m
    }
    // 否则选择最长的捕获（作为回退）
    var best *parser.CapturedNode
    bestLen := -1
    for _, c := range caps {
        if len(c.Text) > bestLen {
            best = c
            bestLen = len(c.Text)
        }
    }
    return best
}
```

### 3.7 内置检测器示例

以下是一些典型的内置检测器：

| 检测器名称 | 语言 | 检测内容 | CWE |
|-----------|------|---------|-----|
| `sql-string-concat` | Go/Python/JS/TS/Ruby | SQL 查询字符串拼接（SQL 注入风险） | CWE-89 |
| `weak-crypto` | Go/Python | 使用 MD5/SHA-1/DES/RC4 弱加密算法 | CWE-327 |
| `hardcoded-secret` | Go/Python/JS/TS/Ruby | 硬编码密码/密钥/Token | CWE-798 |
| `empty-catch` | Java/JS/TS/Python | 空 catch/except 块（吞异常） | CWE-392 |
| `panic-in-library` | Go | 非测试代码中的 panic 调用 | - |
| `http-client-no-timeout` | Go | HTTP Client 未设置超时 | - |
| `python-mutable-default-arg` | Python | 函数参数使用可变默认值 | - |
| `unsafe-rust-unwrap` | Rust | 非测试代码中的 unwrap/expect | - |

## 四、调用关系

### 4.1 依赖的包

```
internal/astquery
    │
    ├─▶ internal/parser        (tree-sitter 绑定和查询执行)
    │       ├─ parser.PreparedQuery
    │       ├─ parser.ParseFile()
    │       ├─ parser.RunPrepared()
    │       └─ parser.QueryResult / parser.CapturedNode
    │
    ├─▶ internal/parser/tsitter  (tree-sitter Go binding)
    │       └─ sitter.Language
    │
    └─▶ 标准库
            ├─ sync              (并发控制)
            ├─ os / filepath     (文件读取)
            ├─ runtime           (GOMAXPROCS)
            └─ sort              (结果排序)
```

### 4.2 被调用方

```
调用 internal/astquery 的包:
    │
    ├─▶ internal/mcp/tools_astquery.go  (MCP 工具层)
    │       ├─ search_ast — 执行任意 AST 查询
    │       └─ analyze_unsafe_patterns — 运行安全规则集
    │
    └─▶ cmd/gortex/lint.go  (CLI 命令)
            └─ gortex lint — 执行 lint 检查
```

### 4.3 完整调用链路图

```
用户/Agent
    │
    ▼
┌──────────────────────────────────┐
│  MCP: search_ast / analyze_unsafe_patterns
│  或 CLI: gortex lint
└──────────────┬───────────────────┘
               │
               ▼
┌──────────────────────────────────┐
│  internal/mcp/tools_astquery.go  │
│  ├─ 从图获取目标文件列表           │
│  ├─ 构建 Options                 │
│  └─ 调用 astquery.Run()          │
└──────────────┬───────────────────┘
               │
               ▼
┌──────────────────────────────────┐
│  astquery.Run()                  │
│  ├─ buildPlan()                  │
│  │     ├─ lookupDetector()       │
│  │     └─ parser.NewPreparedQuery()
│  │
│  ├─ 并行执行 runTarget()          │
│  │     ├─ parser.ParseFile()     │
│  │     ├─ parser.RunPrepared()   │
│  │     ├─ PostFilter（如果有）    │
│  │     └─ SymbolLookup（如果有）  │
│  │
│  └─ 排序并返回结果                │
└──────────────────────────────────┘
```

### 4.4 与 graph 的松耦合

引擎本身**不直接依赖** `internal/graph`，而是通过 `SymbolLookup` 接口实现松耦合：

```go
type SymbolLookup func(graphPath string, line int) (symbolID, symbolName string)
```

MCP 层将这个接口绑定到 `*graph.Graph`，测试时可以注入 mock。

## 五、设计要点

### 5.1 两阶段过滤

**第一阶段（tree-sitter 查询）**：快速匹配结构模式
**第二阶段（PostFilter）**：处理复杂条件（如"goroutine 体内没有 recover 调用"）

这种分离让简单规则保持高效，复杂规则也能表达。

### 5.2 测试文件排除策略

大多数检测器默认 `ExcludeTests = true`，通过 `IsTestPath()` 识别测试文件：

```go
func IsTestPath(absPath string) bool {
    switch {
    case strings.HasSuffix(base, "_test.go"):
        return true
    case strings.HasSuffix(base, ".test.ts"), strings.HasSuffix(base, ".spec.ts"):
        return true
    case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
        return true
    // ... 更多模式
    }
}
```

### 5.3 CWE/OWASP 标准化

每个安全规则都关联 MITRE CWE 和 OWASP Top 10 标签，便于与 SARIF、DefectDojo、GitHub Code Scanning 等工具集成。

### 5.4 可扩展性

检测器注册表是公开的，下游项目可以注册自定义规则：

```go
// 第三方项目可以这样扩展
astquery.RegisterDetector(&astquery.Detector{
    Name:        "my-custom-rule",
    Description: "Detects my specific pattern",
    Languages: map[string]string{
        "go": `((call_expression function: (identifier) @fn) @match (#eq? @fn "myFunc"))`,
    },
})
```

### 5.5 内存安全

预编译查询使用后通过 `plan.close()` 显式释放，避免 CGO 资源泄漏：

```go
func (p *plan) close() {
    for _, q := range p.queries {
        q.Close()
    }
    p.queries = nil
}
```

## 六、使用示例

### 6.1 使用命名检测器

```go
opts := astquery.Options{
    Detector:     "sql-string-concat",
    Targets:      []astquery.Target{{AbsPath: "/path/to/file.go", GraphPath: "src/file.go", Language: "go"}},
    SymbolLookup: graphLookupFunc,
    Resolver:     astquery.DefaultLanguageResolver,
    Limit:        50,
}
result, err := astquery.Run(ctx, opts)
```

### 6.2 使用原始模式

```go
opts := astquery.Options{
    Pattern: `((call_expression function: (identifier) @fn) @match (#eq? @fn "panic"))`,
    Language: "go",
    Targets:  targets,
    Resolver: astquery.DefaultLanguageResolver,
}
result, err := astquery.Run(ctx, opts)
```

### 6.3 MCP 工具调用

```python
# 运行命名检测器
result = mcp.call("gortex/search_ast", {
    "detector": "hardcoded-secret",
    "languages": ["go", "python"],
    "limit": 20
})

# 使用自定义模式
result = mcp.call("gortex/search_ast", {
    "pattern": `((call_expression function: (identifier) @fn) @match (#eq? @fn "fmt.Errorf"))`,
    "language": "go",
    "limit": 10
})
```

### 6.4 CLI 调用

```bash
# 运行所有安全规则
gortex lint --mode=sast

# 运行特定检测器
gortex lint --detector=sql-string-concat

# 使用自定义模式
gortex lint --pattern='((call_expression function: (identifier) @fn) @match (#eq? @fn "panic"))' --language=go
```

## 七、总结

`internal/astquery` 是一个**高性能、可扩展、松耦合**的 AST 搜索引擎：

1. **基于 tree-sitter**：支持 257+ 种语言的精确结构匹配
2. **内置规则丰富**：涵盖 SQL 注入、弱加密、硬编码密钥等常见安全问题
3. **并行执行**：利用多核 CPU 加速大规模代码库扫描
4. **接口化设计**：通过 `SymbolLookup` 和 `LanguageResolver` 实现松耦合
5. **可扩展**：支持运行时注册自定义规则，无需修改核心代码
6. **与图集成**：结果自动丰富符号信息，便于后续分析

该包是 Gortex 安全分析和代码质量检查的核心组件。
