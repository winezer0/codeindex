# internal/resolver 包重构计划

## 一、 核心痛点分析
1. **职责耦合严重**：核心的图解析逻辑与特定框架（如 React Native、Temporal、gRPC）和特定语言（如 C++、Rust、Go）的解析逻辑混杂在同一个包中。
2. **扩展性差**：新增一种语言或框架的支持，需要直接修改核心的 `resolver_*.go` 文件，违背了开闭原则（OCP）。
3. **文件体积与规范**：部分核心文件可能接近或超过 400 行的规范限制，且扁平结构导致目录极难导航。

## 二、 架构重构目标
采用**微内核+插件化**的架构设计：
- **Core (微内核)**：只负责图的遍历、缓存管理、并发调度和基础的边解析分发。
- **Plugins (插件)**：将语言特性（Languages）、框架特性（Frameworks）和特定解析阶段（Passes）抽象为插件，注册到核心引擎中。

## 三、 目录结构规划
建议将扁平的目录结构重构为以下模块化结构：

```text
internal/resolver/
├── core/                 # 核心解析引擎与数据结构 (微内核)
│   ├── engine.go         # 解析主流程调度 (原 resolver_all.go, resolver_resolve.go)
│   ├── cache.go          # 缓存机制 (原 resolver_cache.go)
│   ├── edge.go           # 边处理基础逻辑 (原 resolver_edge.go, resolver_file_edges.go)
│   ├── scope.go          # 作用域管理 (原 scope.go)
│   └── types.go          # 核心接口与数据结构定义 (原 resolver_types.go)
├── passes/               # 通用解析阶段 (标准处理流)
│   ├── function.go       # 函数调用解析 (原 resolver_func.go, resolver_functioncall.go)
│   ├── method.go         # 方法调用解析 (原 resolver_methodcall.go)
│   ├── reference.go      # 引用解析 (原 resolver_ref.go)
│   ├── infer.go          # 类型推断 (原 resolver_infer.go)
│   └── bind.go           # 绑定逻辑 (原 bare_name_scope_bind.go, generic_param_bind.go)
├── languages/            # 语言特定解析器 (插件)
│   ├── golang/           # Go (原 go_builtins_attribution.go, method_receiver_rebind.go)
│   ├── cpp/              # C++ (原 cpp_overload.go)
│   ├── rust/             # Rust (原 rust_scope.go)
│   └── typescript/       # TS/JS (原 lsp_resolve.go, npm_alias.go)
├── frameworks/           # 框架特定解析器 (插件)
│   ├── reactnative/      # RN (原 react_native_bridge.go, fabric_components.go)
│   ├── grpc/             # gRPC (原 grpc_stub_calls.go)
│   ├── database/         # DB (原 mybatis_calls.go, sql_callsites.go)
│   └── temporal/         # Temporal (原 temporal_*.go)
└── crossrepo/            # 跨仓库解析模块
    ├── cross_repo.go     # (原 cross_repo.go, cross_repo_edges.go)
    └── workspace.go      # (原 workspace_membership.go)
```

## 四、 核心接口设计 (插件化基石)
为了解耦，我们需要在 `core` 包中定义标准的解析器接口。所有的语言和框架解析器都实现这些接口：

```go
// internal/resolver/core/plugin.go

// EdgeResolver 定义了特定边解析器的接口
type EdgeResolver interface {
    // Name 返回解析器名称
    Name() string
    // Match 判断该解析器是否能处理这条边
    Match(edge *basetypes.Edge, target string) bool
    // Resolve 执行具体的解析逻辑
    Resolve(ctx *ResolveContext, edge *basetypes.Edge, target string) (resolvedTo string, confidence float64, err error)
}

// PostProcessor 定义了后处理阶段的接口 (如 Go内置函数归因、跨包防护等)
type PostProcessor interface {
    Name() string
    Process(ctx *ResolveContext) error
}
```

在核心的 `Resolver` 结构体中，维护这些插件的注册表：
```go
type Resolver struct {
    // ... 现有字段
    edgeResolvers  []EdgeResolver
    postProcessors []PostProcessor
}

func (r *Resolver) RegisterEdgeResolver(er EdgeResolver) { ... }
```

## 五、 实施步骤 (渐进式重构)

为了避免大规模重构导致代码库不可用或产生大量冲突，建议分 4 个阶段进行：

### 阶段 1：提取 Core 接口与基础结构 (防循环依赖)
1. 创建 `internal/resolver/core` 包。
2. 将 `Resolver` 结构体定义、缓存逻辑、基础类型提取到 `core` 中。
3. **注意**：这一步最容易引发 Go 的循环依赖问题。需要确保 `core` 不依赖任何具体的解析逻辑，只依赖 `graph` 和基础库。

### 阶段 2：隔离 Frameworks 和 Languages
1. 创建 `internal/resolver/frameworks` 和 `internal/resolver/languages` 目录。
2. 将独立性较强的框架代码（如 `temporal_*.go`, `grpc_*.go`, `mybatis_*.go`）移动到对应的子包中。
3. 将这些文件中的函数重构为实现 `EdgeResolver` 或 `PostProcessor` 接口的结构体。
4. 在主包的初始化逻辑中，将这些插件注册到核心 Resolver 中。

### 阶段 3：整理 Passes 和 CrossRepo
1. 将通用的解析逻辑（如方法调用、函数调用）移动到 `internal/resolver/passes`。
2. 将跨仓库逻辑移动到 `internal/resolver/crossrepo`。
3. 此时，原来的 `internal/resolver` 根目录应该只剩下组装逻辑（如 `NewResolver`）和对外的门面接口。

### 阶段 4：规范对齐与测试修复
1. 检查所有重构后的文件，严格执行 **≤400行** 的规范。如果文件过大，按职责进一步拆分。
2. 确保所有公开的接口和函数都加上了**中文注释**。
3. 运行并修复所有的单元测试，确保重构没有破坏现有逻辑。
