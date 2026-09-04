# separser

**Secondary Parser** — 第二阶段补充提取器。

## 定位

`separser` 是 `parser`（tree-sitter AST 解析）的补充阶段。parser 负责结构级节点和边的提取，separser 使用正则、配置扫描等非
AST 手段，提取 parser 不易捕获的节点和边。

```
parser (AST)  →  separser (regex + 契约)  →  enrich (清单 + 上下文)  →  resolver (跨文件解析)
  骨架节点边       补充节点 + 契约节点          模块归属 + import链接        UNRS → 具体节点
```

## 与 parser 的边界

|    | parser            | separser           |
|----|-------------------|--------------------|
| 手段 | tree-sitter AST   | 正则 / 配置扫描 / 模式匹配   |
| 输入 | 源码字节              | 源码字节 + parser 产出的图 |
| 输出 | 结构节点、结构边、UNRS 占位符 | 补充节点、契约节点、框架关系边    |
| 范围 | 单文件               | 单文件                |

separser **不**做跨文件解析（那是 resolver 的职责），也**不**做清单/依赖图生成（那是 enrich 的职责）。

## 子包结构

```
separser/
├── patterns/    — 正则提取规则
│   ├── comments.go      — 注释标签 (//go:generate, // @route GET /api/...)
│   ├── decorators.go    — 装饰器/注解 (@Get, @Profile, #[feature])
│   └── implicit.go      — 隐式调用 (eval, reflect.MethodByName)
├── codescan/    — 源码级协议检测 (HTTP/gRPC/GraphQL/handler bind/thrift)
├── cfgscan/     — 配置/IDL 检测 (OpenAPI/gomod/Drupal/play/filebased)
└── synthesis/   — 事件 → 契约节点合成
```

## 设计原则

1. **补充而非替代** — separser 产出 parser 遗漏的信息，不重复 parser 的工作
2. **文件级操作** — 只看当前文件，不查全局索引
3. **幂等** — 对同一文件多次执行 separser，结果一致
4. **低置信度标记** — 正则提取的边 confidence 低于 AST 提取的边（0.7 vs 0.95）

## 典型提取场景

| 场景                             | parser 能做吗 | separser 方案          |
|--------------------------------|:----------:|----------------------|
| `//go:generate` 指令             |  ❌ 注释被忽略   | 正则匹配注释标签             |
| `@Get('/users')` 路由装饰器         |   ⚠️ 部分    | 正则提取装饰器参数            |
| `r.GET("/path", handler)` 路由注册 |  ❌ 运行时调用   | 正则匹配框架模式             |
| `#[derive(Serialize)]` Rust 派生 |   ⚠️ 不完整   | 正则提取 derive 参数       |
| OpenAPI 路径定义                   |  ❌ 配置非代码   | cfgscan 解析 YAML/JSON |
| gRPC service bind              |   ❌ 框架注册   | codescan 匹配注册模式      |
