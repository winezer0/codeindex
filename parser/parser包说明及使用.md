# `internal/parser` 包说明及使用

## 概述

`internal/parser` 是 Gortex 项目（`github.com/zzet/gortex`）的**多语言代码解析与语义图提取引擎**。它基于 Tree-sitter 语法分析器，支持 100+ 编程语言，将源代码解析为由**节点（Node）**和**边（Edge）**构成的语义代码图。

节点代表代码符号（函数、类型、变量、文件等），边代表符号间的关系（调用、导入、继承等）。

---

## 包结构

```
internal/parser/
├── basetypes/       核心数据类型（Node, Edge, ParseTree 等）
├── tsiface/         提取器接口与注册表
├── config/          YAML 配置类型
├── tsitter/         Tree-sitter C 绑定适配层 + 30+ 语言语法包
├── prequery/        Tree-sitter 查询引擎（预编译查询、对象池）
├── forest/          通用长尾语言提取器（510+ 语言）
├── languages/       90+ 手写语言提取器（Go/TS/Python/Rust/Java/C/C++/C#/PHP/Ruby 等）
├── reglangs/        语言注册中心（注册所有提取器到 Registry）
├── crashpool/       崩溃隔离子进程池
├── detectlang/      语言检测（shebang / 模糊扩展名）
├── sql/             SQL 语句解析工具
├── cpptypes/        C++ 类型标准化
├── go-pointer/      CGo 指针分片（替代 go-pointer 全局锁）
└── languages/langspec/  扩展点（自定义语法、插件、正则回退）
```

---

## 各子包详细说明

### 1. `basetypes` — 核心数据类型

定义语义代码图的基础数据结构，几乎所有其他子包都依赖它。

**核心类型：**

| 类型 | 说明 |
|---|---|
| `Node` | 图节点，代表一个代码符号。字段：`ID`, `Kind`, `Name`, `QualName`, `FilePath`, `StartLine`, `EndLine`, `Language`, `Meta` 等 |
| `Edge` | 图边，代表两个节点间的关系。字段：`From`, `To`, `Kind`, `FilePath`, `Line`, `Confidence`, `Origin` 等 |
| `NodeKind` | 节点类型枚举（~40+），如 `KindFile`, `KindFunction`, `KindMethod`, `KindType`, `KindInterface`, `KindVariable`, `KindImport`, `KindTable`, `KindColumn` 等 |
| `EdgeKind` | 边类型枚举（~60+），如 `EdgeImports`, `EdgeCalls`, `EdgeExtends`, `EdgeImplements`, `EdgeReferences`, `EdgeReads`, `EdgeWrites` 等 |
| `ParseTree` | 引用计数的 tree-sitter 解析树包装器，通过 `Acquire()`/`Release()`/`Close()` 管理生命周期 |
| `EdgeOrigin` | 6 级置信度来源：`OriginLSPResolved` > `OriginLSPDispatch` > `OriginASTResolved` > `OriginASTInferred` > `OriginTextMatched` > `OriginSpeculative` |

**辅助函数：**
- `StubID()` — 生成外部引用的 stub 节点 ID
- `ProxyNodeID()` / `IsProxyNode()` — 跨服务代理节点
- `ModuleNodeID()` — 模块节点 ID（如 `module::npm:lodash@4.0.0`）
- `IsUnresolvedTarget()` / `UnresolvedName()` — 未解析符号引用

---

### 2. `tsiface` — 提取器接口与注册表

定义所有语言解析器必须实现的核心 `Extractor` 接口，以及将文件扩展名/语言名映射到正确提取器的 `Registry`。

**核心类型：**

| 类型 | 说明 |
|---|---|
| `Extractor` 接口 | 方法：`Language()`, `Extensions()`, `Extract(rootPath, filePath, src) → (*ExtractionResult, error)` |
| `ExtractionResult` | 提取结果：`Nodes []*Node`, `Edges []*Edge`, `Tree *ParseTree`, `ConstValues []ConstValue` |
| `Registry` | 注册表，按语言名/扩展名/文件名映射到 Extractor |
| `PreParser` 接口 | 可选扩展：`PreParse(src) → []byte`，用于解析前的源码重写（如 C 预处理器） |

**核心函数：**

| 函数 | 说明 |
|---|---|
| `NewRegistry()` | 创建空注册表 |
| `Registry.Register(e)` | 注册提取器，自动映射扩展名 |
| `Registry.GetByLanguage(lang)` | 按语言名查找 |
| `Registry.GetByExtension(ext)` | 按文件扩展名查找 |
| `Registry.DetectLanguage(filePath)` | 纯文件名检测 |
| `Registry.DetectLanguageContent(filePath, content)` | 内容感知检测（使用 shebang/内容嗅探） |
| `Registry.SupportedLanguages()` | 返回所有已注册语言名 |

---

### 3. `config` — 配置类型

定义可 YAML 映射的配置结构体，用于在不修改 Go 代码的情况下扩展解析器。

| 类型 | 说明 |
|---|---|
| `GrammarSpec` | 自定义 Tree-sitter 语法配置：语言、动态库路径、C 入口点、扩展名 |
| `ExtractorPluginSpec` | 外部命令提取器：语言、扩展名、命令、参数、超时 |
| `FallbackChunkerSpec` | 正则回退解析器：语言、扩展名、正则模式列表 |

---

### 4. `tsitter` — Tree-sitter 适配层

兼容层，封装官方 `go-tree-sitter` 库，提供旧版 `smacker/go-tree-sitter` 的 API 风格。

**核心类型：**
- `Parser` — 支持 `ParseCtx(ctx, old, src)` 上下文感知解析（超时/取消）
- `Node` — 带缓存的 `Type()` 查找（零 CGO 开销），`Content()`, `StartPoint()`, `EndPoint()` 等
- `Query` / `QueryCursor` — 预缓存捕获名的查询

**子包 `tsitter/<lang>/`：** 30+ 语言包，每个导出 `GetLanguage() unsafe.Pointer` 返回编译好的 Tree-sitter 语法指针。

---

### 5. `prequery` — Tree-sitter 查询引擎

高性能、池化的 Tree-sitter S-expression 查询执行层。

**核心类型：**

| 类型 | 说明 |
|---|---|
| `PreparedQuery` | 预编译查询，线程安全 |
| `CapturedNode` | 捕获的节点数据：`Text`, `StartLine`, `EndLine`, `Node` |
| `QueryResult` | `Captures map[string]*CapturedNode` |

**核心函数：**

| 函数 | 说明 |
|---|---|
| `NewPreparedQuery(pattern, lang)` | 编译查询 |
| `RunPrepared(pq, node, src)` | 执行预编译查询 |
| `EachMatch(pq, node, src, fn)` | **高性能流式迭代** — 通过对象池复用内存 |
| `ParseFile(src, lang)` | 解析源码字节（5 秒超时），返回 `*sitter.Tree` |

**对象池：** `parserPool`, `cursorPool`, `matchScratchPool`（sync.Pool），显著减少堆分配。

---

### 6. `forest` — 通用长尾语言提取器

将 `go-sitter-forest` 生态（510+ 语言语法）包装为标准 `Extractor` 接口。

**两种解析策略：**
1. **`extractByTags()`** — 语法提供 `tags.scm` 时使用，基于 nvim-treesitter 捕获约定
2. **`extractByWalker()`** — 回退方案：递归遍历所有命名节点，按节点类型名后缀分类

---

### 7. `languages` — 手写语言提取器

最大的子包，包含 **90+ 语言**的深度语义分析提取器。

**典型能力（以 Go 为例）：**
- 函数/方法/类型/导入/调用/变量/常量
- ORM（Gin/GORM）、PubSub、可观测性、数据流
- Temporal 工作流、gRPC、配置、SQL、函数签名

**其他主要语言：** Python、JavaScript/TypeScript、Java、Rust、C/C++、C#、PHP、Ruby、Dart、Kotlin、Swift 等。

**框架支持文件：** `go_gin.go`, `go_orm.go`, `java_spring_config.go`, `php_laravel.go`, `ruby_orm.go` 等。

---

### 8. `reglangs` — 语言注册中心

注册所有可用语言提取器到 `Registry`。

**两种构建模式（Go build tags）：**

| 模式 | 标签 | 语言数 |
|---|---|---|
| Full | 默认（无标签） | 100+ 手写 + 400+ forest |
| Slim | `slim` | ~30 常用 + ~8 模板引擎 + 少量 forest |

---

### 9. `crashpool` — 崩溃隔离子进程池

在隔离子进程中运行 Tree-sitter 解析，防止 C 语法库的 segfault/OOM/死循环崩溃主进程。

**核心类型：**

| 类型 | 说明 |
|---|---|
| `Pool` | 固定数量的工作子进程管理器 |
| `Result` | 解析结果：`Nodes`, `Edges`, `ParseErrors`, `Crashed`, `Panicked` |
| `Quarantine` | 持久化文件黑名单（JSON），自动跳过导致崩溃的文件 |

**核心函数：**
- `NewPool(cfg)` — 创建并启动池
- `Pool.Submit(relPath, language, content)` — 提交文件解析
- `RunWorker(r, w)` — 子进程入口点

---

### 10. `detectlang` — 语言检测

纯函数语言检测，独立于解析器核心。

| 函数 | 说明 |
|---|---|
| `DetectShebang(content)` | 解析 `#!` shebang 行识别语言 |
| `DetectAmbiguousExt(ext, content)` | 内容探测模糊扩展名（`.h` → C/C++/ObjC，`.m` → ObjC/MATLAB） |

---

### 11. `sql` — SQL 解析工具

正则提取 SQL 字符串中的表引用、列引用和 CREATE TABLE 定义。

| 函数 | 说明 |
|---|---|
| `ExtractTables(query)` | 提取表引用 |
| `ExtractColumns(query)` | 提取列读写引用 |
| `ExtractCreateTables(source)` | 提取 CREATE TABLE 定义 |
| `TableNodeID(dialect, schema, table)` | 生成标准表节点 ID |
| `ColumnNodeID(dialect, schema, table, column)` | 生成标准列节点 ID |
| `IsMigrationPath(filePath)` | 检测 SQL 迁移文件 |

---

### 12. `cpptypes` — C++ 类型标准化

标准化 C++ 类型字符串，用于跨提取器的一致比较。

- `NormalizeCppType(raw)` — 去除模板参数、const/volatile、引用、指针、命名空间前缀

---

### 13. `go-pointer` — CGo 指针分片

替代 `github.com/mattn/go-pointer` 的分片实现，消除全局锁瓶颈（64 个独立 mutex+map 分片）。

---

## 外部项目如何使用 parser 包

### 方式一：直接使用 Registry 模式（推荐）

这是最常用的模式，适用于需要解析多语言代码库的场景。

```go
package main

import (
	"fmt"
	"os"

	"github.com/zzet/gortex/internal/parser/tsmgr"
	"github.com/zzet/gortex/internal/parser/reglangs"
)

func main() {
	// 1. 创建注册表并注册所有语言
	reg := tsiface.NewRegistry()
	reglangs.RegisterAll(reg)

	// 2. 读取源文件
	filePath := "example.go"
	src, _ := os.ReadFile(filePath)

	// 3. 检测语言
	lang, ok := reg.DetectLanguageContent(filePath, src)
	if !ok {
		fmt.Println("无法识别语言")
		return
	}

	// 4. 获取提取器
	ext, ok := reg.GetByLanguage(lang)
	if !ok {
		fmt.Printf("语言 %s 没有对应的提取器\n", lang)
		return
	}

	// 5. 提取节点和边
	rootPath := "/path/to/repo"
	result, err := ext.Extract(rootPath, filePath, src)
	if err != nil {
		fmt.Printf("解析失败: %v\n", err)
		return
	}

	// 6. 使用结果
	for _, node := range result.Nodes {
		fmt.Printf("节点: %s (%s) @ %s:%d\n", node.Name, node.Kind, node.FilePath, node.StartLine)
	}
	for _, edge := range result.Edges {
		fmt.Printf("边: %s -> %s (%s)\n", edge.From, edge.To, edge.Kind)
	}
}
```

### 方式二：使用崩溃隔离池（适用于大规模索引）

适合需要解析数万文件且不希望解析器崩溃影响主进程的场景。

```go
package main

import (
	"github.com/zzet/gortex/internal/parser/crashpool"
	"github.com/zzet/gortex/internal/parser/reglangs"
	"github.com/zzet/gortex/internal/parser/tsmgr"
)

func main() {
	// 注册语言（用于检测）
	reg := tsiface.NewRegistry()
	reglangs.RegisterAll(reg)

	// 创建崩溃隔离池
	pool, err := crashpool.NewPool(crashpool.Config{
		Argv:           []string{"your-worker-binary"},
		Workers:        4,
		RequestTimeout: 30, // 秒
	})
	if err != nil {
		panic(err)
	}
	defer pool.Close()

	// 提交文件解析
	result := pool.Submit("src/main.go", "go", sourceCode)
	if result.Bad() {
		fmt.Printf("解析失败 (crashed=%v panicked=%v)\n", result.Crashed, result.Panicked)
		return
	}

	// 使用 result.Nodes 和 result.Edges
}
```

### 方式三：直接使用 Tree-sitter 查询（适用于 AST 查询）

适合需要直接操作 Tree-sitter AST 进行结构化搜索的场景。

```go
package main

import (
    "github.com/zzet/gortex/internal/parser/prequery"
    "github.com/zzet/gortex/internal/parser/tsitter/golang"
)

func main() {
    src := []byte(`package main

func hello() string {
    return "world"
}`)

    // 解析源码
    tree := prequery.ParseFile(src, golang.GetLanguage())
    defer tree.Close()

    // 编译查询
    pq := prequery.MustPreparedQuery(`(function_declaration name: (identifier) @name)`, golang.GetLanguage())

    // 流式迭代匹配
    prequery.EachMatch(pq, tree.RootNode(), src, func(captures map[string]*prequery.CapturedNode) {
        if name, ok := captures["name"]; ok {
            fmt.Printf("函数: %s\n", name.Text)
        }
    })
}
```

### 方式四：使用 SQL 解析工具

适合需要从源码中提取 SQL 表/列引用的场景。

```go
import "github.com/zzet/gortex/internal/parser/sql"

query := "SELECT u.name, o.total FROM users u JOIN orders o ON u.id = o.user_id"

tables := sql.ExtractTables(query)
columns := sql.ExtractColumns(query)

for _, t := range tables {
    fmt.Printf("表: %s (操作: %s)\n", t.Table, t.Op)
}
for _, c := range columns {
    fmt.Printf("列: %s.%s (操作: %s)\n", c.Table, c.Column, c.Op)
}
```

---

## 构建选项

通过 Go build tags 控制编译的语言范围：

```bash
# 完整模式（100+ 手写 + 400+ forest 语言）
go build ./...

# 精简模式（~30 常用语言，减小二进制体积）
go build -tags slim ./...
```

---

## 依赖关系图

```
外部调用者 (cmd/, indexer, resolver, ...)
        │
        ▼
  ┌──── tsiface (Registry + Extractor 接口)
  │         │
  │         ▼
  │    reglangs (注册所有语言)
  │         │
  │    ┌────┴────┐
  │    ▼         ▼
  │ languages/  forest/     ← 语言提取器实现
  │    │         │
  │    └────┬────┘
  │         ▼
  │    prequery (查询引擎)  ← tsitter (C 绑定适配层)
  │         │
  │         ▼
  │    tree-sitter (C 库)
  │
  ├── basetypes (Node, Edge, ParseTree) ← 被所有组件依赖
  ├── crashpool (崩溃隔离子进程)
  ├── detectlang (语言检测)
  ├── sql (SQL 解析)
  ├── cpptypes (C++ 类型标准化)
  └── config (配置类型)
```

---

## 设计模式

1. **基于接口的可扩展性**：所有提取器实现 `tsiface.Extractor`，注册表可统一分发
2. **三级语言覆盖**：手写深度提取器 > Forest 通用提取器 > 正则回退 > 外部插件
3. **Build tag 编译**：slim/full 模式控制二进制体积
4. **崩溃隔离**：子进程运行 Tree-sitter，崩溃文件自动隔离
5. **对象池化**：解析器、游标、查询缓冲区复用，显著降低 GC 压力
6. **引用计数解析树**：`ParseTree` 使用原子引用计数，多提取器可安全共享
