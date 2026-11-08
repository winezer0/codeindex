# codeindex — 代码关系索引引擎

Java、C#、Rust、PHP、C、C++ 已完成统一词法事实、消费者、resolver 及四 module 完整工作区验收，历史证据见[六语言实施方案](TODO/[已实施]Java及其余五语言词法绑定实施方案.md)和[C++ 验收记录](TODO/[已实施]Cpp词法绑定实施记录.md)。真实项目首批泛型 throws 修复见[首批评估记录](TODO/[已实施]六语言真实项目评估首批记录.md)。后续 [C# 评估](TODO/[已实施]CSharp真实项目词法绑定评估记录.md)修复接口继承、构造函数调用归属及恢复语法的参数计数；[Rust 评估](TODO/[已实施]Rust真实项目词法绑定评估记录.md)修复 turbofish 泛型调用遗漏。当前 parser 契约 51、Java extractor 34、C# extractor 38、Rust extractor 44、PHP extractor 37、C extractor 6、C++ extractor 26、resolver 规则 50、lexical wire 8、import semantics 9，旧索引需重建；各批次质量结果及最终验收状态以关联记录为准。

Go、Python、JavaScript、TypeScript、Kotlin 已接入统一词法绑定及持久化。Kotlin 扩大回归问题已修复，见[Kotlin 验收记录](TODO/[已实施]Kotlin词法绑定验收记录.md)和[修复记录](TODO/[已实施]Kotlin扩大回归修复验收记录.md)。缺乏类型、导入、宏或依赖证据时保留 unknown，不凭同名候选确认源码或内置目标。

## CLI 语义分析开关

命令行默认不启动语义分析 provider，可按需启用：

- `--go-analysis`：启用 Go 编译器级类型分析。
- `--enable-tstypes`：启用 Tree-sitter 类型分析。
- `--enable-scip`：启用 SCIP 语义分析。
- `--enable-lsp`：启用 LSP 语义分析。

任意 provider 启用后，索引器会自动启用语义增强阶段。

## 一、项目概述

`codeindex` 是一个高性能的代码关系索引引擎，将多种编程语言的源代码解析为语义图（Graph），用于代码审计、API
契约检测、依赖分析和跨服务调用链追踪。

### 核心能力

- **多语言解析**：当前验证支持
  C、C++、C#、Go、Java、JavaScript、Kotlin、PHP、Python、Rust、TypeScript；完整边界见 [LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md)
- **语义图构建**：将代码结构（函数、类、接口、调用关系）持久化为知识图谱
- **API 契约检测**：自动识别 HTTP/gRPC/GraphQL/WebSocket 等通信端点
- **跨文件/跨仓库解析**：跨文件引用解析、多仓库符号匹配
- **污点传播分析基础**：数据流边（EdgeArgOf/EdgeReturnsTo）参数/返回值追踪
- **公共规则能力**：[ruleengine](ruleengine/README.md) 提供规则格式、加载校验、文本匹配、端点及原生流查询；[完整扫描引擎](ruleengine/engine/README.md) 提供调度、冻结计划、候选、增强重试、源码摘录和 SARIF。调用者提供规则库并复用公共 Session；模型复核、审计编排与最终裁决由调用者负责。MGSAST 已接入原生 Session 并移除旧 Graphprov/ScanEngine；迁移验收记录见[实现笔记](implementation-notes.md)。

### 适用场景

- 代码安全审计（漏洞模式匹配、攻击面分析）
- 微服务 API 拓扑发现与契约管理
- 依赖关系分析与变更影响评估
- 框架入口点识别与死代码检测

---

## 二、架构设计

### 2.1 四层分层

```
┌─────────────────────────────────────────────────────────┐
│                    indexer (Layer 4)                    │
│                   纯调度器 — 管线编排                      │
├─────────────────────────────────────────────────────────┤
│                   contracts3 (Layer 3)                   │
│            契约引擎 — API 端点检测与配对                    │
├─────────────────────────────────────────────────────────┤
│                    resolver (Layer 2)                   │
│           图边解析引擎 — UNRS 占位符 → 具体节点             │
├─────────────────────────────────────────────────────────┤
│                     parser (Layer 1)                     │
│            单文件 AST 分析 — 节点/边/事件 产出              │
└─────────────────────────────────────────────────────────┘
```

| 层级             | 职责                            | 输入         | 输出                               |
|----------------|-------------------------------|------------|----------------------------------|
| **parser**     | 单文件 Tree-sitter AST 分析        | 源码字节       | `ExtractionResult{Nodes, Edges}` |
| **resolver**   | 跨文件引用解析、UNRS 占位符解析            | 图 + UNRS 边 | 解析后的边（指向具体节点）                    |
| **contracts3** | API 契约检测、provider/consumer 配对 | 图事件节点      | `Contract` + `CrossLink`         |
| **indexer**    | Phase 0→1→2→3 管线编排            | 仓库路径       | 完整的代码语义图                         |

### 2.2 管线流程

```
索引管线（Phase 0 → Phase 1 → Phase 2 → Phase 3）

Phase 0: PRE-SCAN（仓库级预备扫描）
  ├─ 模块清单扫描（go.mod / package.json / pom.xml / Cargo.toml）
  ├─ 依赖图构建 → KindModule 节点 + EdgeDependsOnModule
  ├─ 包管理器 workspace 检测（npm/pnpm/Cargo）
  └─ TypeScript 路径别名预加载（tsconfig.json paths）

Phase 1: PER-FILE（逐文件解析）
  ├─ parser.Extract() → AST 节点/边
  ├─ Coverage 域过滤（func_shape/type_shape/constants/concurrency/pubsub）
  ├─ 契约合成（parser 事件 → Contract）
  ├─ 框架入口点检测（Alembic/Next.js/ASP.NET/Spring）
  ├─ 仓库前缀标记（多仓库隔离）
  └─ 图写入（graph.AddBatch）

Phase 2: RESOLVE（跨文件边解析）
  ├─ UNRS 边解析（同包优先 → import 可达 → 跨 repo）
  ├─ 数据流材料化（EdgeArgOf/EdgeReturnsTo → KindParam）
  ├─ 接口实现推断（结构性 implements 边）
  ├─ 裸名作用域绑定（局部变量/参数解析）
  ├─ Go 方法接收者类型修复
  ├─ 外部调用占位节点合成（external-call:: 节点）
  ├─ 语言内置符号解析（Python eval / PHP system / JS eval 等）
  ├─ TypeScript 路径别名解析（@/* → 实际路径）
  ├─ 跨仓库解析（目录索引 + 模块索引 + 缓存 + workspace 门控）
  ├─ 导入路径解析（relative / npm / workspace / go module）
  ├─ 推测性分发（动态分发模式 → 低置信度边）
  └─ 跨包守卫（import 可达性门控 → 回退不可达边）

Phase 3: GRAPH（图级契约处理）
  ├─ 契约配对（按 workspace/project 隔离 + canonical join）
  ├─ 孤儿契约绑定（基于名称模糊匹配）
  ├─ 包装器内联展开（BFS 遍历调用图）
  └─ 路由前缀拼接（框架 Router 前缀 → 契约路径）
```

### 2.3 多仓库支持

```
MultiIndexer 编排模式
├── RegisterWorkspace() — 注册 workspace 与成员 repo
├── SetCrossWorkspaceDeps() — 声明跨 workspace 依赖
├── IndexAll() — 多仓库并发索引
│   ├── Phase 0–3 每 repo 独立执行（组内串行、组间并行）
│   └── runGlobalCrossRepoResolve() — 全局跨仓库解析
└── workspaceFn — repo → workspace 映射回调
```

**解析优先级（分层策略）**：

| 优先级 | 条件                 | 置信度  |
|:---:|--------------------|:----:|
|  1  | 同包匹配               | 0.95 |
|  2  | import 可达目录        | 0.85 |
|  3  | 同仓库兜底              | 0.70 |
|  4  | 跨 repo 同 workspace | 0.60 |
|  5  | 全局首个匹配             | 0.50 |

---

## 三、核心模块

### 3.1 contracts3 — 契约引擎

```
contracts3/
├── contract.go              Contract/Registry/Extractor 定义
├── codescan/                源码 regex 检测（http/grpc/graphql/handlerbind/thrift）
├── cfgscan/                 配置/IDL 检测（openapi/gomod/drupal/play/filebased）
├── synthesis/               parser 事件 → Contract 合成
└── matching/                跨文件契约处理
    ├── match.go             provider↔consumer 配对 + 孤儿检测
    ├── wrapper/             内联包装器展开
    ├── prefix/              路由前缀拼接
    ├── guard/               路由守卫
    ├── bind/                orphan 契约绑定（NameBased/GRPC/OpenAPI）
    └── endpoint/            端点路径解析（const 引用 + 复合字面量）
```

**契约类型**：

- HTTP 路由（gin/Echo/FastAPI/Spring/Express/NestJS）
- gRPC service/RPC
- GraphQL 查询/变更
- 消息队列 topic（Kafka/RabbitMQ/NATS/Redis pub/sub）
- WebSocket 事件
- 环境变量引用（os.Getenv / process.env）
- OpenAPI 规范路径
- 依赖注入（Spring/NestJS/Guice）

### 3.2 resolver — 图边解析引擎

```
resolver/
├── resolver.go              核心协调器 + ResolveAll 入口
├── resolve.go               ResolverContext 索引 + 分层解析
├── lookup_indexes.go        reachability index + directory lookup
├── imports/                 导入路径解析
│   ├── relative.go          relative / npm / workspace / go module
│   ├── module.go            dep module 路径匹配
│   └── gate.go              HasLanguage / NodesByKindLang
├── passes/                  解析 passes（12 个）
│   ├── resolve.go           UNRS→resolved 核心管线
│   ├── infer.go             接口/重写推断
│   ├── builtins.go          Go builtins
│   ├── builtins_lang.go     Python/PHP/JS/Java/Ruby/C# builtins
│   ├── bare_name_bind.go    裸名作用域绑定
│   ├── rebind_receivers.go  接收者类型修复
│   ├── external_calls.go    外部调用占位节点
│   ├── speculative.go       推测性分发（动态分发模式）
│   ├── resolve_guard.go     跨包调用守卫
│   ├── file_edges.go        文件级边物化编排
│   └── cpp_overload.go      C++ 重载解析
├── crossrepo/               跨仓库引用解析
│   ├── resolve.go           分层跨仓库解析主逻辑
│   ├── dir_index.go         目录索引（精确 + 末段回退）
│   ├── module_index.go      依赖模块索引
│   ├── cache.go             作用域候选缓存
│   └── workspace.go         workspace 索引 + import 可达性
├── tsalias/ tsaliasutil/     TypeScript 路径别名
└── concurrency.go           并发安全注解
```

### 3.3 indexer — 调度器

```
indexer/
├── indexer.go               indexer 结构体 + New + IndexCtx + 生命周期
├── phase_0_prescan.go       Phase 0 预备扫描（模块/workspace/别名）
├── phase_1_parse.go         Phase 1 基础语法索引
├── phase_2_enrich.go        Phase 2 图增强与导入依赖物化
├── phase_3_resolve.go       Phase 3 边解析与语义增强
├── phase3_passes.go         Phase 3 契约图级推导
├── multi.go                 MultiIndexer 多仓库编排
├── walk.go                 文件遍历 + 排除规则
├── coverage.go             Coverage 域过滤
├── prefixer.go             仓库前缀 + QualName 推导
├── transform.go            内容变换管线（BOM/外部命令）
├── shadow.go               影子交换（冷启动 bulk load）
├── dataflow.go             数据流材料化
├── contracts.go            契约合成协调
├── tsalias_resolve.go       TS 路径别名解析
├── config.go               配置结构体
└── result.go               索引结果
```

---

## 四、快速开始

### 4.1 单仓库索引

```go
package main

import (
    "context"
    "log"

    "github.com/winezer0/codeindex/graph/graph_memory"
    "github.com/winezer0/codeindex/indexer"
    "github.com/winezer0/parser/tsmgr"
    "log/slog"
)

func main() {
    // 1. 创建内存图存储
    g := graph_memory.New()

    // 2. 注册所有语言提取器
    reg := tsmgr.NewRegistry()
    reg.RegisterAll()

    // 3. 配置索引器
    cfg := indexer.DefaultConfig()
    cfg.EnableLSP = false       // 需要系统安装 LSP 二进制

    logger := slog.Default()

    // 4. 创建索引器
    idx, err := indexer.New(g, reg, cfg, logger)
    if err != nil {
        log.Fatal(err)
    }
    defer idx.Close()

    // 5. 执行全量索引
    result, err := idx.IndexCtx(context.Background(), "/path/to/repo")
    if err != nil {
        log.Fatal(err)
    }

    log.Printf("Indexed: files=%d nodes=%d edges=%d duration=%dms",
        result.FileCount, result.NodeCount, result.EdgeCount, result.DurationMs)
}
```

### 4.2 多仓库索引

```go
func main() {
    g := graph_memory.New()
    reg := tsmgr.NewRegistry()
    reg.RegisterAll()
    logger := slog.Default()

    // 创建多仓库索引器
    mi := indexer.NewMultiIndexer(g, reg, logger)

    // 注册 workspace 及成员
    mi.RegisterWorkspace("myapp", []string{"frontend", "backend", "shared"})

    // 声明跨 workspace 依赖
    mi.SetCrossWorkspaceDeps("myapp", "lib")

    // 配置各仓库
    repos := []indexer.RepoConfig{
        {RootPath: "/repos/frontend", RepoPrefix: "frontend", WorkspaceID: "myapp"},
        {RootPath: "/repos/backend", RepoPrefix: "backend", WorkspaceID: "myapp"},
        {RootPath: "/repos/shared", RepoPrefix: "shared", WorkspaceID: "myapp"},
    }

    // 执行多仓库索引
    result, err := mi.IndexAll(context.Background(), repos)
    if err != nil {
        log.Fatal(err)
    }

    log.Printf("Multi-repo: repos=%d nodes=%d edges=%d crossRepo=%d",
        len(result.RepoResults), result.TotalNodes, result.TotalEdges, result.CrossRepoResolved)
}
```

### 4.3 使用 SQLite 持久化

```go
import "github.com/winezer0/codeindex/graph/graph_sqlite"

func main() {
    store, err := graph_sqlite.Open("code-graph.sqlite")
    if err != nil {
        log.Fatal(err)
    }
    defer store.Close()

    g := graph_memory.New()  // 或 store 直接作为 Store

    // 其余流程同 4.1
    idx, _ := indexer.New(g, reg, cfg, logger)
    result, _ := idx.IndexCtx(ctx, "/path/to/repo")
}
```

---

## 五、配置说明

### IndexConfig

```go
type IndexConfig struct {
    // 并发与性能
    MaxWorkers        int     // 并发 worker 数，0 = NumCPU
    MaxFileSize       int64   // 单文件最大字节，0 = 不限
    MaxExtractMillis  int64   // 单文件解析超时（毫秒）

    // 排除规则
    ExcludePatterns   []string // Glob 排除模式

    // 多仓库支持
    RepoPrefix        string  // 多仓库模式下的仓库前缀
    WorkspaceID       string  // workspace 标识（硬边界）

    // Coverage 域开关
    EnableFuncShape   bool    // 函数形参节点（KindParam/KindGenericParam/KindClosure）
    EnableTypeShape   bool    // 类型别名/组合边
    EnableConstants   bool    // 常量/枚举节点
    EnableConcurrency bool    // 并发边（EdgeSpawns/EdgeSends/EdgeRecv）
    EnablePubSub      bool    // 消息队列主题节点

    // 功能开关
    CrashIsolation    bool    // 子进程崩溃隔离
    EnableLSP         bool    // LSP 辅助解析
    EnableSCIP        bool    // SCIP 语义索引
    // Contracts（API 契约提取）已强制启用，无需配置开关
    HTTPClientAliases []string // 自定义 HTTP 客户端函数别名
}
```

---

## 六、关键概念

### 6.1 边类型（EdgeKind）

| 边类型          | 含义      | 来源                   |
|--------------|---------|----------------------|
| `calls`      | 函数调用关系  | parser 提取            |
| `imports`    | 导入依赖关系  | parser 提取            |
| `implements` | 接口实现关系  | resolver 推断          |
| `member_of`  | 符号→所属类型 | parser 提取            |
| `param_of`   | 参数→函数   | parser 提取 + dataflow |
| `arg_of`     | 实参→形参   | parser 数据流           |
| `returns_to` | 返回值→调用方 | parser 数据流           |
| `defines`    | 文件→符号包含 | parser 提取            |
| `provides`   | 符号→契约提供 | contracts3           |
| `consumes`   | 符号→契约消费 | contracts3           |

### 6.2 节点类型（NodeKind）

| 节点类型        | 含义     |
|-------------|--------|
| `function`  | 函数/方法  |
| `type`      | 类型定义   |
| `interface` | 接口     |
| `file`      | 源文件    |
| `module`    | 模块/包   |
| `contract`  | API 契约 |
| `param`     | 函数参数   |
| `constant`  | 常量     |
| `field`     | 结构体字段  |

### 6.3 置信度模型

|    置信度    | 来源        | 说明                    |
|:---------:|-----------|-----------------------|
|   0.95    | AST 精确解析  | 源码结构确定的引用             |
|   0.90    | LSP 辅助    | 编译器验证的引用              |
|   0.85    | Import 可达 | import 路径可达的匹配        |
|   0.70    | 同仓库       | 无 import 证据的同 repo 匹配 |
|   0.60    | 跨 repo    | 跨仓库 workspace 内匹配     |
|   0.50    | 全局兜底      | 全图首个同名匹配              |
| 0.05–0.45 | 推测性       | 动态分发模式（低置信度）          |

---

## 七、测试

```bash
# 运行全部测试
go test ./...

# 仅运行 indexer 测试
go test ./indexer/... -v

# 运行跨仓库测试
go go test ./resolver/crossrepo/... -v

# 运行契约引擎测试
go test ./contracts3/... -v
```

**测试覆盖率**：1015+ 测试用例，全部通过。

---

## 八、许可证

内部项目，未经授权不得外传。
