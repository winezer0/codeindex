# mgcodesec bug 分析报告

本文档从 `parser` 包的图输出格式开始，沿 `codeindex/resolver3`、`indexer3` 等上层链路分析当前代码中存在的主要 bug。分析重点是 parser 新的统一 `ToNode`/`UNRS` ID 格式与上层旧格式解析逻辑之间的不一致。

## 结论摘要

当前最主要的问题是：`parser` 已经大量输出统一格式目标 ID，例如：

```text
UNRS::[function]::[helper]::[]::[-1]::[-1]::[Language:go]
UNRS::[import]::[./user]::[]::[-1]::[-1]::[PkgName:./user]::[ImportType:module]
```

但 `codeindex` 上层 resolver/import/pass 仍在多处按旧格式处理：

```text
UNRS::helper
import::./user
```

这会导致普通函数调用、import 可达性、内置函数、本地变量/参数绑定、跨仓库解析等链路出现系统性漏解析，最终影响调用图、数据流和 `mgsast` 路径分析的准确性。

## P0: 普通未解析调用边无法按名称解析

### 证据

parser 侧已使用 `ToNode` 生成统一格式未解析调用目标：

- `parser/languages/golang/call_edges.go:87`
- `parser/languages/python/edges.go:124`
- `parser/languages/typescript/calls_processor.go:31`
- `parser/languages/c_lang/calls.go:19`

典型输出形态：

```text
UNRS::[function]::[helper]::[]::[-1]::[-1]::[Language:go]
```

但 resolver 仍直接去掉 `UNRS::` 前缀后，把剩余整段当作符号名：

- `codeindex/resolver3/resolve.go:107`
- `codeindex/resolver3/resolve.go:273`

关键逻辑：

```go
target := strings.TrimPrefix(e.To, unresolvedPrefix)
return r.resolveByName(ctx, e, target)
```

`resolveByName` 会查 `ctx.nodesByName[name]`。对于统一格式，实际传入的是：

```text
[function]::[helper]::[]::[-1]::[-1]::[Language:go]
```

而不是 `helper`，因此无法匹配真实函数节点。

### 影响

普通本地/跨文件调用如 `helper()`、`run()`、`execSync()` 等可能保留为 unresolved，调用图断裂。后续 SAST 的调用链、污点传播、跨函数路径分析都会受影响。

### 建议

将 `resolveEdge` 中的未解析目标提取统一改为：

- 优先使用 `basetypes.ParseUnifiedNodeID(e.To)`；
- 或复用 `codeindex/graph/repoutils.UnresolvedName(e.To)`；
- 保留旧格式 `UNRS::helper` 兼容。

## P0: import 边解析仍只识别旧 `import::...` 格式

### 证据

TypeScript/Python/JavaScript import 边已通过 `ToNode` 输出统一 `UNRS::[import]...`：

- `parser/languages/typescript/imports.go:111`
- `parser/languages/python/imports.go:48`
- `parser/languages/python/imports.go:144`
- `parser/languages/javascript/imports.go:177`

但 import resolver 多处仍只识别旧格式：

- `codeindex/resolver3/imports/relative.go:31`
- `codeindex/resolver3/imports/relative.go:70`
- `codeindex/resolver3/imports/relative.go:104`
- `codeindex/resolver3/imports/relative.go:136`
- `codeindex/resolver3/imports/relative.go:175`
- `codeindex/resolver3/lookup_indexes.go:36`

例如：

```go
if !strings.HasPrefix(to, "import::") {
    continue
}
```

统一格式 import 目标不会满足这个条件。

### 影响

以下解析可能直接跳过：

- TypeScript/JavaScript 相对 import，如 `import { User } from "./user"`；
- Python module import/from import；
- NPM package import；
- workspace import；
- Go module/project internal import 的统一格式兼容。

import 边无法解析到文件节点后，`buildReachabilityIndex` 也无法建立正确的 import 可达目录，进一步影响调用解析的跨文件候选过滤。

### 建议

为 import target 增加统一解析函数：

- 旧格式 `import::./foo` 返回 `./foo`；
- 统一格式 `UNRS::[import]... [PkgName:./foo]` 返回 `./foo`；
- 已解析 `NODE::[import]... [PkgName:xxx]` 也应能提取 `PkgName`。

所有 `ResolveRelativeImports`、`ResolveNPMImports`、`ResolveWorkspaceImports`、`ResolveProjectInternalImports`、`ResolveGoModuleImports` 和 `buildReachabilityIndex` 应统一调用该函数。

## P1: `SourceImport` 的 imported call 不会重新匹配到仓库内真实定义

### 证据

Go/Python/Java 等语言对于 imported call 会生成带 `PkgName` 的 ToNode，并标记 `SourceImport`：

- `parser/languages/golang/call_edges.go:92`
- `parser/languages/golang/call_edges.go:249`
- `parser/languages/python/edges.go:68`
- `parser/languages/python/edges.go:108`
- `parser/languages/java/nodes.go:301`

`SourceImport` 在 source 分类中被定义为 transient，而不是 external：

- `parser/basetypes/const_tonode_source.go:16`
- `parser/basetypes/const_tonode_source.go:34`

但 resolver 的二次匹配只处理 external source：

- `codeindex/resolver3/resolve.go:438`

关键逻辑：

```go
if !basetypes.IsExternalSource(e.Source) {
    continue
}
```

`SourceImport` 不满足该条件，因此 imported call 不会进入 `resolveImportedCall`。

### 影响

当导入包实际在当前 workspace/index 中存在定义时，例如：

```go
pkg.Func()
```

或：

```python
module.fn()
```

边可能仍指向一个由 import path 生成的临时目标 ID，而不是具体函数/方法节点。调用图和 SAST 调用流会因此缺失真实跳转。

### 建议

Pass 2 应覆盖 `SourceImport`，可考虑：

```go
if !basetypes.IsExternalSource(e.Source) && !basetypes.IsTransientSource(e.Source) {
    continue
}
```

或者更精确地只纳入 `SourceImport`。同时应明确区分：

- 标准库/依赖外部调用；
- 工作区内 import；
- 暂未判定 import。

## P1: resolver 后处理 pass 仍按旧 UNRS 逻辑处理

### 证据

以下 pass 仍直接 trim `UNRS::` 或使用旧格式判断：

- `codeindex/resolver3/passes/bare_name_bind.go:60`
- `codeindex/resolver3/passes/builtins_lang.go:19`
- `codeindex/resolver3/passes/resolve_guard.go:75`

典型逻辑：

```go
name := strings.TrimPrefix(e.To, "UNRS::")
if name == "" || strings.ContainsAny(name, ".*:") {
    return ""
}
```

统一格式必然包含 `::`、`[`、`]` 等结构字段，因此这些 pass 会把合法目标误判为非 bare name 或无法识别的名字。

### 影响

可能失效的能力包括：

- 本地变量、参数引用绑定到 `KindLocal` / `KindParam`；
- 语言内置函数识别，如 Go `len`、Python `print` 等；
- 弱置信度跨包解析的 guard 回滚；
- 数据流 materialization 的输入边质量。

### 建议

这些 pass 应统一使用 `repoutils.UnresolvedName` 或 `basetypes.ParseUnifiedNodeID` 提取有效名字，并按 `NodeKind` 判断处理路径：

- `KindLocal` / `KindParam` 进入 bare-name binding；
- `KindFunction` 进入 builtin/call 解析；
- `KindMethod` 使用 `Method` 或 `Name`；
- `KindImport` 使用 `PkgName` 或 `ImportType`。

## P1: 跨仓库 resolver 对统一 UNRS 目标截取错误

### 证据

跨仓库 resolver 使用最后一个 `::` 之后的内容作为目标名：

- `codeindex/resolver3/crossrepo/resolve.go:141`

```go
func extractCrossRepoName(nodeID string) string {
    if idx := strings.LastIndex(nodeID, "::"); idx >= 0 {
        return nodeID[idx+2:]
    }
    return ""
}
```

旧格式 `repo::UNRS::Foo` 会返回 `Foo`，但统一格式：

```text
UNRS::[function]::[Foo]::[]::[-1]::[-1]::[Language:go]::[ArgCount:1]
```

会返回：

```text
[ArgCount:1]
```

### 影响

跨仓库调用解析会用错误名字查候选节点，导致 workspace 内跨 repo 调用无法解析，或者极端情况下错误匹配。

### 建议

跨仓库 resolver 应复用 `repoutils.UnresolvedName`，同时保留多仓库复合格式兼容：

```text
<repoPrefix>::UNRS::[function]::[Foo]...
```

## P2: Go import 的 source 分类语义容易误导上层

### 证据

Go import 判断函数注释说明“外部包，非标准库”：

- `parser/languages/golang/helpers.go:179`

实现为：第一个路径段包含 `.` 认为是外部依赖。

但 `emitImport` 中：

- 外部依赖设置为 `SourceImport`；
- 非外部依赖设置为 `SourceStd`。

位置：

- `parser/languages/golang/imports.go:76`

```go
if isExternalGoImport(importPath) {
    importEdge.Source = basetypes.SourceImport
} else {
    importEdge.Source = basetypes.SourceStd
}
```

### 影响

`SourceStd` 被 `IsExternalSource` 视为外部来源，但这里所有非 dotted-first-segment 的 Go import 都会被打成 std，包括项目内部路径或 module-relative 路径的可能情况。  
反过来，真正第三方依赖被打成 `SourceImport`，又不会被 `IsExternalSource` 捕获。

这会让 resolver 对“标准库、第三方依赖、工作区内部 import”的判断不稳定。

### 建议

重新梳理 Go import source 策略：

- 标准库应明确识别为 `SourceStd`；
- 第三方依赖应为 `SourceDep` 或其他 external source；
- 工作区内/暂未判定 import 应为 `SourceImport`；
- 不应只靠第一个路径段是否含 `.`` 来决定最终 source。

## P2: 文件节点先生成 ID，后补 PkgName，ID 不会同步更新

### 证据

pipeline 在 handler 提取 package 前创建 file node 并调用 `InitID()`：

- `parser/pipeline/handler.go:118`
- `parser/pipeline/handler.go:126`

随后语言 handler 才设置 `em.PkgName`：

- `parser/languages/golang/handler.go:61`

最后统一补齐空 PkgName/QualName：

- `parser/pipeline/handler.go:167`
- `parser/languages/langutils/pkgname.go:48`

`FillPkgNames` 只更新 `Node.PkgName` 和 `QualName`，不会重新生成 ID。

### 影响

文件节点以及任何在 `em.PkgName` 设置前创建的节点，可能出现：

- `Node.PkgName` 已补齐；
- 但 `Node.ID` 内仍不包含对应 package 信息。

如果下游依赖 ID 中的 package 字段做匹配，会产生不一致。当前多数语言 handler 会在 `ExtractNodes` 开始时设置 `em.PkgName`，所以主要风险集中在 file node 和早期创建节点。

### 建议

可选方案：

- 在创建 file node 前先派生 package；
- 或让 file node ID 不承载 package 语义，并在规范中明确；
- 或 `FillPkgNames` 在安全条件下同步更新 ID 并重建相关边。

## 修复优先级建议

1. 先统一 unresolved/import target 解析入口，禁止 resolver 直接 `TrimPrefix("UNRS::")` 或硬判 `import::`。
2. 修复 `ResolveAll`、import resolver、bare-name/builtin/guard/crossrepo pass 的调用点。
3. 重新定义并测试 `SourceImport`、`SourceDep`、`SourceStd` 的边界。
4. 补充表驱动测试，覆盖统一格式和旧格式兼容。

## 建议新增测试场景

- Go：同文件 `helper()` 调用解析到真实函数节点。
- Go：`fmt.Println` 标准库 source 分类正确。
- Go：工作区内部包 `pkg.Func()` 重新匹配到真实节点。
- TypeScript：`import { foo } from "./foo"` 的 import 边解析到文件节点。
- TypeScript：`foo()` 调用从统一 `UNRS::[function]` 解析到函数节点。
- Python：`from app.util import run` 和 `run()` 解析到真实节点。
- Builtin：Go `len`、Python `print` 能生成 builtin 节点并重写边。
- Bare name：局部变量/参数 reads 边能绑定到 `KindLocal` / `KindParam`。
- Crossrepo：`repo::UNRS::[function]::[Foo]...` 能解析出 `Foo`。

## 验证限制

本次分析为静态代码审查。当前环境中 `go` 和 `git` 命令不可用：

```text
go : The term 'go' is not recognized
git : The term 'git' is not recognized
```

因此未能运行 `go test ./...`，也未能通过 `git status` 检查工作区状态。
