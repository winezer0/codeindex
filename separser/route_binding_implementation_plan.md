# separser 路由处理函数绑定实施方案

## 1. 目标

完善正则路由提取后的 Provider 绑定，确保路由关系指向真实处理函数，而不是路由注册函数。

目标图关系：

```text
handler ──Provides────> http::GET::/users/{p1}
http::GET::/users/{p1} ──RouteToHandler──> handler
```

正则提取器只提取路由事实和 handler 候选，不直接生成 `RouteToHandler`。`RouteToHandler` 继续由 `Provides` 统一派生。

## 2. 当前问题

`codescan/http.go` 当前优先使用当前文件中能够匹配的函数节点；匹配失败时，路由 Contract 可能使用注册函数作为 `SymbolID`
。这会生成错误关系：

```text
route ──RouteToHandler──> InitRouter
```

对于跨文件函数、包限定函数、方法 handler、变量 handler 和闭包，当前文件级提取无法可靠完成绑定。

## 3. 设计原则

1. 正则提取保持无 AST 依赖。
2. `separser` 只负责当前文件事实提取，不承担完整跨文件解析。
3. 当前文件节点优先，随后使用全局符号索引补充绑定。
4. 无法确认真实 handler 时，保留路由 Contract，但不伪造 `Provides` 或 `RouteToHandler`。
5. 注册函数只保留 `Emits`、`Reads` 等注册证据，不能作为路由 Provider。
6. 统一使用 `basetypes.EdgeProvides` 和 `basetypes.EdgeRouteToHandler`。

## 4. 数据模型

在 `contractmodel` 增加路由绑定信息，避免将候选信息散落在字符串元数据中：

```go
type RouteBinding struct {
    HandlerName        string
    HandlerCandidates  []string
    RegistrationSymbol string
    Role               string
    Resolution         string
    Confidence         float64
}
```

`Contract` 增加可选的 `RouteBinding` 字段。`SymbolID` 只有在 handler 已确认绑定时才设置。

解析状态建议使用：

- `local`：当前文件节点直接匹配；
- `global`：全局符号索引匹配；
- `inferred`：通过变量、包限定名或类型方法推断；
- `unresolved`：无法确认处理函数。

## 5. 实施阶段

### 阶段一：修正正则提取结果

修改：

- `separser/codescan/http.go`
- `separser/contractmodel/contract.go`

工作内容：

1. 保留现有框架正则和 Contract 提取逻辑；
2. 扩展 handler 表达式识别，支持 `pkg.Handler`、方法名和简单变量；
3. 保存 handler 候选及注册函数信息；
4. 当前文件匹配成功时设置真实 `SymbolID`；
5. 匹配失败时不回退到注册函数。

### 阶段二：增加统一绑定阶段

修改：

- `separser/synthesis/from_events.go`
- `separser/synthesis/extract.go`
- `separser/synthesis/finalize.go`

增加路由 handler resolver：

1. 优先解析 `RouteBinding.HandlerCandidates`；
2. 查询当前文件节点；
3. 查询全局符号索引或 resolver 提供的节点索引；
4. 解析包名、导入别名、类型名和方法名；
5. 解析失败时清空 `SymbolID`，保留 Contract 和候选信息。

由于 `ExtractFile` 当前是文件级 API，跨文件解析应放在全局合并或 resolver 阶段，不应让正则 extractor 直接依赖全局数据库。

### 阶段三：统一边派生

保持：

- `synthesis/contract_graph.go` 只根据 Provider 的 `SymbolID` 生成 `Provides`；
- `synthesis/commit.go` 调用 `graphrelations.EnsureRouteProvides`；
- 不在 `codescan` 中直接创建 `RouteToHandler`。

对于未解析的 Contract，不生成以下错误关系：

```text
InitRouter ──Provides────> route
route ──RouteToHandler──> InitRouter
```

### 阶段四：多 handler 和特殊形式

处理以下形式：

- middleware + endpoint handler；
- `pkg.Handler` 包限定函数；
- `Type.Method` 方法 handler；
- 闭包 handler；
- handler 变量的简单赋值；
- 动态表达式和反射调用。

middleware 可以保留普通调用关系，但默认只将 endpoint handler 作为路由 Provider。动态表达式只保留候选，不伪造确定关系。

### 阶段五：扫描链路适配

修改 `mgsast` 路径扫描逻辑：

1. 路由 source 通过 `RouteToHandler` 定位真实 handler；
2. handler 与 sink 位于同一节点时允许零跳数内部路径；
3. 路由前缀仍然作为路径前缀保留；
4. 正常情况下规则只需 `route_to_handler + calls`；
5. `reads` 仅作为兼容性或注册证据，不作为路由绑定依据。

## 6. 置信度建议

建议根据绑定证据计算置信度，而不是只使用框架固定值：

| 场景         |          建议置信度 |
|------------|---------------:|
| 直接绑定函数或方法  |           1.00 |
| 当前文件节点名称匹配 |           0.95 |
| 全局符号索引匹配   |           0.88 |
| 变量或包限定名推断  |           0.75 |
| 动态候选       |           0.50 |
| 无法绑定       | 不生成 Provider 边 |

最终边的置信度取路由识别置信度和 handler 绑定置信度的较低值。

## 7. 测试计划

### 单元测试

覆盖：

1. 同文件普通函数 handler；
2. 跨文件 handler；
3. 包限定函数；
4. 方法 handler；
5. 闭包 handler；
6. middleware 和 endpoint；
7. 无法解析 handler；
8. 不把注册函数生成 Provider；
9. `Provides` 派生唯一 `RouteToHandler`；
10. 路径和方法标准化。

### 集成测试

重新生成真实 SQLite 图，验证：

```text
http::GET::/unsafe/dig
  -[route_to_handler]-> DigHost
  -[calls]-> exec.Command
```

同时验证 source 和 sink 位于同一 handler 时仍能产生发现结果。

## 8. 实施顺序与风险控制

建议顺序：

1. Go Gin/Echo/Chi/Fiber；
2. 当前文件和跨文件函数绑定；
3. 同节点扫描路径修复；
4. Java Spring、Express/NestJS、Flask/FastAPI；
5. PHP、Rust 及配置型路由；
6. 全量 SQLite 重建和规则回归。

主要风险是跨文件符号缺失、动态 handler 和多 handler 语义不明确。处理原则是保留候选事实、降低置信度或暂不生成边，不使用注册函数作为错误回退目标。

## 9. 完成标准

- 正则 extractor 不依赖 AST；
- 已解析路由的 `RouteToHandler` 始终指向真实 handler；
- 未解析路由不会错误指向注册函数；
- `RouteToHandler` 全部由 `Provides` 派生；
- Go 路由漏洞链通过真实 SQLite 图验证；
- 规则不再依赖 `reads` 才能完成正常路由到 handler 的定位；
- 各已支持框架均有对应测试和明确的未解析行为。

## 10. UNRS 占位关系生命周期（修订）

本节修订并优先于前文关于“未解析时不生成边”和“所有 `RouteToHandler` 必须由 `Provides` 派生”的表述。

### 10.1 separser 合成阶段

当正则发现 `DigHost`，但当前文件和可用符号索引都无法确认其真实节点时，必须使用 `basetypes.ToNode` 生成标准 UNRS
ID，不能手工拼接字符串：

```go
basetypes.ToNode{
    NodeKind:   basetypes.KindFunction,
    Name:       "DigHost",
    IsResolved: false,
}.ToNodeID()
```

此时先生成占位路由边：

```text
http::GET::/unsafe/dig
  -[RouteToHandler]-> UNRS::function::DigHost
```

实际持久化的 ID 使用 `ToNodeID()` 生成的完整 canonical ID；上面的短 ID 仅用于文档展示。

### 10.2 resolver 阶段

当前 resolver 已经遍历所有非 import 的 UNRS `Edge.To`，因此可以解析 `RouteToHandler` 的目标端点：

```text
route ──RouteToHandler──> UNRS::DigHost
route ──RouteToHandler──> NODE::...::DigHost
```

resolver 不解析 `Edge.From`。因此禁止使用以下形式作为未解析 Provider：

```text
UNRS::DigHost ──Provides──> route
```

### 10.3 解析成功后的关系补齐

`RouteToHandler -> UNRS` 被解析为真实 handler 后，必须补生成：

```text
DigHost ──Provides──> route
route ──RouteToHandler──> DigHost
```

补边过程需要去重，不能产生重复的 `Provides` 或 `RouteToHandler`。如果仍需保持“正常路由边全部由 `Provides` 派生”，则解析成功后应重新运行
`EnsureRouteProvides`，并删除对应的临时占位边。

### 10.4 未解析结果

如果 resolver 最终仍无法找到 handler，保留：

```text
route ──RouteToHandler──> UNRS::...::DigHost
```

同时保留原始 handler 候选和注册位置信息，供后续 resolver、LSP 或增量索引继续处理；不得回退绑定到 `InitRouter`。

### 10.5 验收补充

测试必须覆盖以下生命周期：

1. regex 产生 canonical UNRS 路由目标；
2. resolver 将 `RouteToHandler.To` 从 UNRS 改写为真实节点；
3. 解析成功后补齐真实 handler 的 `Provides`；
4. resolver 失败时保留 UNRS 边；
5. `Provides` 的 `From` 端点始终不能是 UNRS；
6. SQLite 重建后边的目标和反向查询结果保持一致。

## 11. Parser 与 separser 的职责边界（新增修订）

Gin 等已由 parser 支持的框架，不改为全部使用 HTTP 正则。路由事实的来源优先级为：

```text
parser AST 路由事件
  > separser HTTP 正则补充
  > UNRS 占位目标
```

### 11.1 Gin parser 主流程

Gin parser 负责识别路由调用、规范化路径，并将 handler 候选附加到路由事件：

```text
e.GET("/unsafe/dig", DigHost)
  -> route_event
  -> route_handlers = [DigHost]
  -> InitRouter --Emits--> route_event
```

注册函数只表示路由注册证据，不作为默认 Provider。

### 11.2 separser 正则补充流程

HTTP 正则只处理以下情况：

1. parser 未支持的框架或路由写法；
2. parser 识别到路由但没有 handler 候选；
3. parser 事件信息不完整，需要补充方法、路径或框架元数据。

如果 parser 和正则识别到同一路由，应按 Contract ID 合并，parser 事实优先，正则结果作为补充证据，不得重复生成 Contract 或边。

### 11.3 统一绑定结果

parser 和正则产生的路由事实都进入 synthesis 的统一 handler binding 阶段：

```text
已确认 handler
  -> handler --Provides--> route
  -> EnsureRouteProvides

未确认 handler
  -> route --RouteToHandler--> canonical UNRS handler
  -> resolver 后续解析 Edge.To
```

因此 Gin 的 AST 解析和 HTTP 正则不是两套并行的路由关系实现，而是“主解析 + 补充提取 + 统一合成”。
> RouteToHandler note: `route_to_handler` is a query-time projection derived from `provides`; it is not persisted by
> parser or codeindex. References below describing persisted dispatch edges are historical design context.
