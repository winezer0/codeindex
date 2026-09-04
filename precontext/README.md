# context

**Parser Context Builder** — 管线前置阶段，为后续阶段准备只读上下文。

## 定位

`context` 是索引管线的 **Phase 0**，必须在 parser 之前运行。它扫描仓库的清单文件和目录结构，构建 parser 和后续阶段依赖的只读查找表。

```
context (Phase 0)  →  parser (Phase 1)  →  separser (Phase 1.5)  →  enrich (Phase 2)  →  resolver (Phase 3)
 产出只读上下文       消费上下文打标签      补充提取                  import 链接              跨文件解析
```

## 与其他阶段的数据交换

| 产出                   | 消费者               | 用途                                        |
|----------------------|-------------------|-------------------------------------------|
| `*ParserContext`     | parser            | 注入 ModuleName / ModuleRoot / Dependencies |
| `*PackageIndex`      | enrich/importlink | import 路径→目录解析                            |
| `[]Spec` (依赖清单)      | enrich/module     | 生成 KindModule 节点 + EdgeDependsOnModule    |
| `*TSAliasCollection` | parser, separser  | 展开 `@/*` → 实际路径                           |
| `CoverageConfig`     | parser, separser  | 域过滤开关                                     |

## 子包结构

```
context/
├── manifest/        — 清单文件解析 (go.mod, package.json, Cargo.toml, pom.xml ...)
├── packageindex/    — 包名→目录映射索引 (PackageIndex)
├── tsalias/         — TypeScript 路径别名表 (tsconfig.json paths)
└── build.go         — ParserContext 构造入口
```

## 设计原则

1. **只读** — context 产出后不再修改，各阶段只消费不写入
2. **前置** — 必须第一个运行，后续阶段依赖其产出
3. **无图操作** — context 不读写图，只做文件扫描和索引构建
4. **幂等** — 对同一仓库多次执行结果一致

## ParserContext 结构

```go
type ParserContext struct {
    Workspace *WorkspaceContext  // Root, RepoPrefix, WorkspaceID, ProjectID
    Module    *ModuleContext    // Root, Language, ModuleName, Dependencies, WorkspacePkgs, PathAliases
}
```

parser 在提取每个节点时，从 ParserContext 获取 ModuleName 并写入节点元数据，避免后续阶段二次扫描。
