# astquery

## 作用

`astquery` 是基于 tree-sitter 的结构化代码查询引擎。它面向已经确定的文件集合执行查询，不负责遍历代码图或决定仓库范围。调用方可以使用原始
S-expression，也可以使用包内置的命名检测器。

主要用途包括：

- 在 Go、Python、JavaScript、TypeScript、Java、PHP、Ruby、Rust 等代码中查找结构，而不是简单文本匹配；
- 执行 SAST、安全卫生和代码审查规则；
- 为匹配结果补充文件位置、捕获文本、检测器严重级别和封闭符号 ID。

## 服务定位

`astquery` 是一个源码级 AST 查询基础库，不是独立的索引服务、图数据库服务或漏洞结论服务。它要求调用方已经确定待扫描的文件范围，然后对文件源码执行
tree-sitter 结构查询。

当前仓库中还没有生产 Go 服务直接调用 `astquery`，只有包内测试和集成测试。结合 Gortex 的 MCP 分层以及当前 `codeindex` /
`mgsast` 的职责边界，推荐按下面方式使用：

```text
MCP / HTTP transport
        |
        v
codeindex query adapter  ------>  astquery.query
        |                              |
        |                              v
        |                         AST matches
        v
codeindex graph evidence
        |
        v
mgsast audit service  ------>  rule semantics / vulnerability / finding / SARIF
```

### 两类调用场景

| 场景                       | 推荐使用位置                              | 说明                                                                       |
|--------------------------|-------------------------------------|--------------------------------------------------------------------------|
| `search_ast`、按语法结构查找源码   | `codeindex/tools/query` 的 AST 查询适配层 | 将请求转换为 `query.Run` 或 `query.RunOnSource`，返回结构匹配证据；不负责漏洞定性                |
| `analyze sast`、代码审查和安全审计 | `mgsast` 审计服务                       | 使用 `astquery` 产生候选匹配，再结合图查询、source/sink/sanitizer、规则语义生成 finding 和 SARIF |

`codeindex` 的公共查询服务应保持 rule-neutral：它可以提供 AST 匹配、节点、边和数据流路径等证据，但不应在服务层决定漏洞类别、严重度或最终审计结论。当前仓库的
`rules/sast`、`rules/hygiene` 和 `rules/review` 更适合作为可注入的规则包，由上层审计服务显式选择和注册。

因此，若只需要结构化源码查询，可以在 `codeindex/tools/query` 增加薄适配层；若需要完整漏洞扫描，应由 `mgsast` 的审计编排服务调用
`astquery`，而不是把漏洞结论塞进 `codeindex` 的图查询服务。

## 工作原理

1. `Options.Targets` 提供文件绝对路径、图路径和语言名称。
2. 引擎按“查询 + 语言”编译并缓存 tree-sitter 查询。
3. 每个目标文件独立解析，使用 worker pool 并发执行。
4. 优先使用 `@match` 捕获作为结果锚点；没有该捕获时使用最长捕获节点。
5. 结果按文件和起始行稳定排序，并应用 `Limit`、测试文件过滤和可选 `SymbolLookup`。

内置检测器由 `rules.RegisterAll` 显式注册到调用方提供的注册表。检测器可以为不同语言提供不同查询，并通过 `PostFilter` 对
AST 查询结果做第二阶段过滤。

## 基本用法

```go
import (
    "github.com/winezer0/codeindex/others/astquery/detector"
    "github.com/winezer0/codeindex/others/astquery/query"
    "github.com/winezer0/codeindex/others/astquery/rules"
)

if err := rules.RegisterAll(detector.DefaultRegistry); err != nil {
    return err
}
ctx := context.Background()
result, err := query.RunOnSource(ctx, query.Options{
	Detector:      "hardcoded-secret",
	ExcludeTests:  true,
	Limit:         20,
}, "config.go", "go", []byte(`package p

const token = "example"
`))
if err != nil {
	return err
}
for _, match := range result.Matches {
	fmt.Printf("%s:%d %s\n", match.File, match.Line, match.Text)
}
```

对已索引文件执行原始查询时，填充 `Targets` 并设置 `Pattern`：

```go
result, err := query.Run(ctx, query.Options{
	Pattern: "(function_declaration name: (identifier) @name)",
	Targets: []query.Target{{
		AbsPath: "C:/repo/main.go", GraphPath: "repo/main.go", Language: "go",
	}},
	SymbolLookup: lookupSymbol,
})
```

`RunOnSource` 适合测试、编辑器缓冲区和已经在内存中的源码；`Run` 适合一批磁盘文件。两种模式都要求 `Pattern` 与 `Detector`
至少设置一个，二者同时设置时以检测器模式为准。

## 常用 API

- `detector.ListDetectors()`：获取已注册检测器名称；
- `detector.DescribeDetectors()`：获取名称、描述、语言、严重级别、CWE、OWASP 和标签；
- `detector.LookupDetector(name)`：读取一个检测器定义；
- `detector.RegisterDetector(d)`：注册项目自定义检测器；
- `detector.DetectorsByCategory("sast")`：按分类获取检测器；
- `language.DefaultResolver`：使用内置语言绑定；
- `query.IsTestPath(path)`：判断路径是否符合项目约定的测试文件命名。

## 包结构与职责

当前包采用“查询引擎、检测器注册、规则实现、语言解析”分层设计。目录结构如下：

```text
astquery/
├── *_test.go                 # 跨子包集成测试
├── query/
│   ├── engine.go             # 查询计划、AST 查询与结果组装
│   └── engine_test.go
├── detector/
│   ├── detector.go           # 检测器模型与注册表
│   └── detector_test.go
├── language/
│   ├── languages.go          # 语言名称到 tree-sitter grammar 的映射
│   └── languages_test.go
├── rules/
│   ├── registry.go           # 规则类别聚合与显式注册
│   ├── sast/                 # SAST 规则
│   ├── hygiene/              # 代码卫生规则
│   └── review/               # Go/Python 等代码审查规则
└── userrules/
    ├── user_rules.go         # TOML 用户规则加载
    └── user_rules_test.go
```

### 子包说明

| 包               | 主要职责                                            | 典型入口                                            |
|-----------------|-------------------------------------------------|-------------------------------------------------|
| `query`         | 构建查询计划，解析源码，执行 tree-sitter AST 查询，并将匹配结果组装为扫描结果 | `query.Run`、`query.RunOnSource`                 |
| `detector`      | 定义检测器元数据和规则规格，负责注册、查找、分类、校验及注册表快照               | `detector.Registry`、`detector.RegisterDetector` |
| `language`      | 将语言名称解析为对应的 tree-sitter grammar，并提供默认语言解析器      | `language.DefaultResolver`                      |
| `rules`         | 聚合内置 SAST、hygiene、review 规则；显式注册到调用方提供的注册表      | `rules.RegisterAll`                             |
| `rules/sast`    | 提供安全漏洞检测规则                                      | `sast.Register`                                 |
| `rules/hygiene` | 提供调试残留和代码卫生规则                                   | `hygiene.Register`                              |
| `rules/review`  | 提供正确性和代码审查规则                                    | `review.Register`                               |
| `userrules`     | 读取并校验 TOML 格式的用户规则，将规则写入默认或指定注册表                | `userrules.LoadUserRulesFileInto`               |

### 依赖方向

```text
language  ───────────────┐
                         v
detector  <─────────── query
    ^                      ^
    ├── rules              |
    └── userrules ─────────┘

根目录集成测试 ──────> query / detector / language / rules / userrules
```

- `query` 只依赖抽象的 `detector.Registry` 和 `language.Resolver`，不包含具体规则实现。
- `rules` 只负责聚合规则类别并依赖 `detector`，不会反向依赖 `query`。
- `userrules` 负责配置解析和注册，不参与 AST 查询执行。
- 根目录仅保留跨子包集成测试，不再提供生产代码或兼容 façade。
- 新代码应直接依赖需要的子包，降低耦合并避免隐式共享全局规则状态。

### 典型使用方式

直接使用 `query` 时，需要显式调用 `rules.RegisterAll`：

```go
import (
    "github.com/winezer0/codeindex/others/astquery/detector"
    "github.com/winezer0/codeindex/others/astquery/query"
    "github.com/winezer0/codeindex/others/astquery/rules"
)

registry := detector.NewRegistry()
if err := rules.RegisterAll(registry); err != nil {
    return err
}
```

`query.Options.Registry` 可以注入独立的 `detector.Registry`，适合单元测试、多租户或需要隔离用户规则的场景：

```go
registry := detector.NewRegistry()
userrules.LoadUserRulesDataInto(data, registry)

result, err := query.Run(sourceDir, query.Options{Registry: registry})
```

## 注意事项

- `Target.AbsPath` 用于读取源码，`Target.GraphPath` 用于结果和图查询，二者不要混用。
- 未提供 `Resolver` 时使用默认解析器；不支持的语言会被跳过或产生执行错误。
- `Limit`、`MaxMatchText` 和并发数为保护性参数；大范围扫描时应由上层先完成仓库、路径等范围过滤。
- 检测器默认排除测试文件，原始查询默认不排除，需按场景显式设置 `ExcludeTests`。
