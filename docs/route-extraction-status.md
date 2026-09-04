# 路由提取实现情况

## 1. 分析范围

本文对比 `codeindex/_references/webapi` 中的参考实现，以及当前 `parser` 和 `codeindex/separser` 的路由提取能力。

状态定义：

- **已支持**：已有对应的基础路由提取能力。
- **部分支持**：基础形式已支持，但组合、跨文件或元数据能力不完整。
- **未实现**：当前没有对应的路由提取实现。

## 2. 未完整覆盖的路由方案

| 方案                           | 状态    | 当前缺口                                                                                                                                                                               |
|------------------------------|-------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Rust Actix-web               | 未实现   | 缺少 `#[get]`、`#[post]` 等属性宏，以及 `web::resource().route()` builder 路由提取。[参考实现](../_references/webapi/surface/src/extractors/actix.ts)                                                 |
| Go gorilla/mux               | 未实现   | 缺少 `HandleFunc().Methods()`、`PathPrefix()`、`Subrouter()` 和正则参数提取。[参考实现](../_references/webapi/godoclive/internal/extractor/gorilla.go)                                             |
| Go 高级静态解析                    | 部分支持  | Gin、Echo、Chi、Fiber、net/http 基础路由已有；但缺少常量/字符串拼接、条件分支、辅助函数跟踪、跨文件 router 传递和 struct field receiver。[参考实现](../_references/webapi/routemap/README.md)                                   |
| SST                          | 未实现   | 缺少 `infra/*.ts` 中 `.route("GET /path", ...)` 形式的基础设施路由。[参考实现](../_references/webapi/surface/src/extractors/sst.ts)                                                                 |
| Next.js Pages Router         | 部分支持  | `parser` 主要支持 App Router；`separser` 的文件路由支持不完整，缺少完整的 `pages/api` handler、`src/app`、`src/pages` 及方法推断。[参考实现](../_references/webapi/surface/src/extractors/nextjs.ts)                |
| Next Server Actions          | 未实现   | 缺少 `serveractions` 目录、`'use server'` 文件和导出函数动作入口提取。[参考实现](../_references/webapi/surface/src/extractors/server-actions.ts)                                                          |
| NestJS WebSocket             | 未完整实现 | 缺少 `@WebSocketGateway`、`@SubscribeMessage` 事件入口和 namespace 处理。[参考实现](../_references/webapi/surface/src/extractors/nestjs.ts)                                                       |
| NestJS code-first gRPC       | 部分支持  | proto 和常规 gRPC 已有，缺少 `@GrpcMethod`、`@GrpcStreamMethod`。[参考实现](../_references/webapi/surface/src/extractors/nestjs.ts)                                                              |
| Connect RPC                  | 未完整实现 | proto/gRPC 基础能力已有，缺少 Connect toolchain/transport 识别。[参考实现](../_references/webapi/surface/src/extractors/grpc.ts)                                                                   |
| FastAPI WebSocket            | 未实现   | 普通 HTTP decorator 已有，缺少 `@app.websocket()` 路由。[参考实现](../_references/webapi/surface/src/extractors/fastapi.ts)                                                                      |
| FastAPI `api_route`          | 未完整实现 | 缺少 `methods=[...]` 的多 HTTP 方法展开。                                                                                                                                                   |
| Flask 多方法路由                  | 部分支持  | `@app.route` 已识别，但当前基本发出 `ANY`，没有正确解析 `methods=['GET', 'POST']`。[当前实现](../../parser/languages/python/flask.go)                                                                     |
| Django URL 组合                | 部分支持  | 直接 `path`、`re_path`、`url` 已支持，缺少 `include()` 的跨模块前缀合并。[当前实现](../../parser/languages/python/django.go)                                                                              |
| Django REST Framework        | 未实现   | 缺少 ViewSet 自动 CRUD、`@action(detail=...)`、APIView 方法和 `@api_view`。[参考说明](../_references/webapi/api_extractor/api_extractor/extractors/python/README_DJANGO.md)                      |
| Django Channels WebSocket    | 未实现   | 缺少 `websocket_urlpatterns` 提取。[参考实现](../_references/webapi/surface/src/extractors/django.ts)                                                                                       |
| Rails 完整路由 DSL               | 部分支持  | 目前主要是简单 `resources`、HTTP 动词和 `match`；缺少准确 REST 动词、`namespace`/`scope`、`member`/`collection`、`root` 和路由绑定。[当前实现](../separser/codescan/handlerbind.go)                               |
| Laravel 路由组                  | 部分支持  | 基础 `Route::xxx`、`resource`、`group` 已有，缺少完整嵌套 prefix、`routes/api.php` 自动 `/api` 前缀以及 middleware/controller group 语义。[参考实现](../_references/webapi/surface/src/extractors/laravel.ts) |
| Azure Functions HTTP Trigger | 未实现   | 缺少 C# `[HttpTrigger(..., Route="...")]` 触发器入口提取。[参考实现](../_references/webapi/azf-http-trigger-counter/index.js)                                                                    |
| OpenAPI/Swagger 增强能力         | 部分支持  | `separser` 能提取 `paths` 和 HTTP 方法，但缺少规范文件发现规则、参数、认证信息和更丰富的 endpoint 元数据。[参考实现](../_references/webapi/surface/src/extractors/openapi.ts)                                             |

## 3. 基础能力已覆盖

以下方案已有基础实现，不属于完全缺失：

- Gin、Echo、Chi、Fiber、net/http 基础方法路由；
- Express 基础方法路由；
- Fastify、Hapi、Hono；
- NestJS 基础 HTTP decorator；
- Spring 基础 mapping annotation；
- Laravel 基础 `Route::xxx`；
- OpenAPI 基础 `paths/methods`；
- proto、Go gRPC 注册及常规 gRPC 消费者。

## 4. 建议优先级

1. Go `gorilla/mux`；
2. routemap 的 Go 高级静态解析能力；
3. Rust Actix-web；
4. Django REST Framework；
5. FastAPI、Flask、Django 的多方法与组合路由；
6. Next.js Pages Router、SST、Server Actions；
7. Azure Functions HTTP Trigger；
8. Rails DSL 完整化。

## 5. 接入注意事项

`routemap` 是项目级、跨文件解析器，而当前 `parser` 和 `separser` 主要承担单文件解析。因此建议将其作为 `codeindex` 的可选 Go
路由增强阶段：

```text
parser/separser 文件级事实
        +
routemap 项目级高级事实
        ↓
统一 RouterFact、去重、handler 绑定和 contract 生成
```

建议保留 parser 已确认结果，使用 routemap 补充跨文件 handler、middleware、条件分支、confidence 和诊断信息，避免重复生成路由节点。

## 6. 完整实施方案

### 6.1 总体目标

在不破坏现有路由结果的前提下：

- 补齐参考项目中的非 routemap 路由方案；
- 统一 parser、separser 和配置文件扫描器的路由语义；
- 通过项目级增强阶段接入 routemap 的 Go 高级解析能力；
- 保证路由、handler、middleware、contract 和增量索引结果一致。

总体流程：

```text
Phase 0：indexer precontext/module 扫描
    ↓
Phase 1：parser + separser 文件级解析
    ↓
Phase 1.5：项目级路由增强与合并
    ├─ parser/separser 已有路由事实
    └─ routemap Go 高级路由事实
    ↓
Phase 2：图增强
    ↓
Phase 3：跨文件 resolver 和 contract 处理
```

### 6.2 实施原则

1. `parser` 负责单文件主解析。
2. `separser` 负责单文件兜底，不承担项目级扫描。
3. `routemap` 只作为 Go 项目级高级解析后端。
4. 优先扩展现有 `RouterFact`，不建立平行路由模型。
5. parser 已确认的事实不能被低置信度结果覆盖。
6. 所有路由结果必须经过统一规范化、去重和 handler 绑定。
7. routemap 失败不能阻塞主索引流程。

## 7. 阶段一：完善 parser/separser 能力

### 7.1 P0：路由正确性和高价值框架

#### Go `gorilla/mux`

在 Go 路由处理器中增加：

- `Handle`、`HandleFunc`；
- `.Methods("GET", "POST")`；
- `PathPrefix`；
- `Subrouter`；
- `{id:[0-9]+}` 等正则参数。

需要同时支持普通变量、链式调用和子路由前缀组合。

#### FastAPI、Flask、Django

- FastAPI：`websocket`、`api_route(methods=[...])`、router 前缀组合；
- Flask：解析 `methods=[...]`，不再将多方法路由统一降级为 `ANY`；
- Django：`include()` 跨文件前缀、`re_path` 参数、DRF `APIView`、ViewSet、`@action`、`@api_view`；
- Django Channels：解析 `websocket_urlpatterns`。

#### Next.js、NestJS、Actix

- Next.js Pages Router、`pages/api`、`src/app`、`src/pages`；
- NestJS `@WebSocketGateway`、`@SubscribeMessage`、`@GrpcMethod`、`@GrpcStreamMethod`；
- Actix-web 属性宏和 builder 路由。

#### Azure Functions

增加 C# `[HttpTrigger(..., Route="...")]` 的 HTTP 触发器提取，并区分函数名、授权级别和 route。

### 7.2 P1：扩展型入口和元数据

- SST infrastructure routes；
- Next Server Actions；
- Rails `namespace`、`scope`、`member`、`collection`、`root` 和完整 REST 动词；
- Laravel 嵌套 prefix、middleware/controller group、`routes/api.php` 前缀；
- OpenAPI/Swagger 文件发现、参数、认证和 endpoint 元数据；
- Connect RPC transport/toolchain 信息。

### 7.3 各类实现归属

| 能力类型             | 推荐实现位置                        |
|------------------|-------------------------------|
| 语言语法/注解/装饰器      | `parser/languages`            |
| 文件路径型入口          | `codeindex/separser/cfgscan`  |
| 文件级正则兜底          | `codeindex/separser/codescan` |
| 跨文件 Go 路由        | indexer Phase 1.5 + routemap  |
| 最终 contract/edge | 现有 synthesis/resolver 流程      |

## 8. 阶段二：统一路由事实模型

优先扩展 `parser/basetypes.RouterFact`，增加或统一以下字段：

```text
source             parser / separser / routemap
confidence         exact / high / inferred
conditional        是否位于条件分支
middleware         中间件列表
raw_path           原始路径
normalized_path    统一路径
diagnostics        解析诊断
```

统一以下行为：

- HTTP 方法列表展开；
- `ANY` 仅用于确实无法确定方法的情况；
- Gin `:id`、Echo `:id`、net/http `{id}` 等路径格式归一化；
- 保留原始路径，不丢失框架语法；
- handler candidate 与函数节点绑定；
- 路由到 handler 的边只生成一次；
- 动态路径标记为 dynamic，不强行猜测；
- 条件路由标记 `conditional=true`。

建议使用两级身份：

```text
逻辑路由键：method + normalized_path
证据键：module + file + line + method + path + handler
```

## 9. 阶段三：indexer Phase 1.5 接入 routemap

### 9.1 插入位置

当前 `parseFileBatch` 完成后，parser/separser 结果已通过文件级 synthesis 写入图；之后、`Phase2EnrichGraph` 之前新增项目级路由增强阶段。

对应流程位置：

- 文件解析：[phase1.go](../indexer/phase1.go)；
- 全量解析完成：[indexer.go](../indexer/indexer.go)；
- Phase 2：[indexer.go](../indexer/indexer.go)；
- Phase 3：[phase2_resolve.go](../indexer/phase2_resolve.go)。

建议新增：

```text
Indexer.Phase1_5EnrichRoutes(ctx)
```

### 9.2 输入边界

复用 indexer Phase 0 已生成的：

- repository context；
- module root；
- 文件列表；
- build 配置；
- project/repository ID。

不重新发现 `go.mod`，不重复执行 module 扫描。

需要注意：当前 `routemap.ExtractRoutes` 内部仍会调用 `go/packages`。第一版只保证 module 发现不重复；如果性能不满足，再扩展
routemap 的低层 API，使其接收已有 package graph。

### 9.3 组件结构

建议新增：

```text
codeindex/enrich/gorouter/
  adapter.go       routemap → RouterFact
  merge.go         parser/separser/routemap 合并
  cache.go         module 级缓存
  diagnostics.go   诊断转换
```

建议通过接口隔离实现：

```go
type GoRouteEnricher interface {
    Enrich(ctx context.Context, input ModuleContext) (Result, error)
}
```

### 9.4 全量和增量索引

全量索引：

```text
parseFileBatch
→ Phase 1.5 routemap
→ Phase2EnrichGraph
→ Phase3ResolveGraphReport
```

增量索引：

```text
重解析受影响文件
→ 确定受影响 Go module
→ 重跑该 module 的 routemap
→ 替换该 module 的旧路由事实
→ Phase2
→ Phase3
```

不能只追加新结果，否则删除或修改路由后会残留旧节点。缓存键至少应包含：

- module source fingerprint；
- build 配置；
- routemap 版本；
- 解析选项。

## 10. 路由事实合并规则

1. parser 的 `resolved` 结果作为主事实。
2. separser 结果仅在 parser 没有对应事实时生效。
3. routemap 用于补充跨文件 handler、middleware、常量路径和 router 组合。
4. 同一逻辑路由只生成一个最终 contract。
5. 多个 handler 不互相覆盖，合并为 candidate 集合。
6. `exact` 可生成确定路由。
7. `high` 作为高可信路由保留来源。
8. `inferred` 作为候选事实，不覆盖确定结果。
9. `conditional` 路由保留，但必须带条件标记。
10. handler 名称不唯一时不强行绑定。
11. 所有 routemap 诊断都应保留，不因降级而静默丢失。

## 11. routemap 高级能力的使用边界

以下能力直接影响路由完整性：

- 跨文件 router 传递：决定能否找到真实注册位置；
- helper 跟踪：决定能否发现被函数封装的路由；
- 常量/字符串拼接：决定能否还原完整路径；
- struct receiver：决定能否识别 `a.router` 的真实类型；
- 条件分支：决定路由是否应标记为条件存在。

middleware 不影响 method/path，本阶段可作为可选元数据处理；后续再用于认证、权限和路由链分析。

## 12. 测试和验收标准

### 12.1 单元和 golden 测试

覆盖：

- 每个新增框架的最小正例；
- 多方法路由；
- 嵌套路由和 prefix；
- 跨文件 helper；
- 常量和字符串拼接；
- 条件分支；
- struct field receiver；
- middleware 链；
- 动态路径；
- parser 与 routemap 重复发现。

### 12.2 负例测试

- 自定义 `Router.Get` 不应误判为框架路由；
- 普通 HTTP client 调用不应变成服务端路由；
- 不完整动态表达式不应被错误确定；
- handler 名称冲突时不应错误绑定；
- package 加载失败时主索引仍能完成。

### 12.3 集成和性能验收

- 全量索引和增量索引结果一致；
- 同一路由不产生重复 contract/node/edge；
- 旧 parser 路由测试无回归；
- 多 module 项目结果正确；
- build tags 和平台配置可控；
- 记录 routemap 执行耗时、路由数、诊断数、重复数和失败数；
- 对比启用前后的扫描耗时和内存。

## 13. 灰度发布策略

建议提供三种模式：

```text
off     不启用 routemap
auto    仅在 Go 路由事实不完整时启用
force   对符合条件的 Go module 启用
```

默认采用 `auto`，观察以下指标后再扩大范围：

- 新增有效路由数量；
- 重复路由数量；
- unresolved/dynamic 数量变化；
- handler 绑定成功率；
- 索引耗时和失败率。

## 2026-09-03 已完成实施项

本轮代码已完成并提交：

- parser：Gorilla mux、FastAPI WebSocket/API methods、Flask methods、Actix resource、Django REST、Django Channels、Azure
  Functions HTTP Trigger、NestJS WebSocket Gateway。
- separser：Gorilla mux fallback、Next.js `src/pages`/`src/app` 与 Pages API 单方法推断、NestJS code-first gRPC provider。
- codeindex：routemap Phase 1.5 接入，复用 Phase 0 module/path 扫描，支持 `off/auto/force`，并保留 parser 已确认事实。

## 14. 最终交付物

- 非 routemap 框架路由实现及测试；
- 统一 RouterFact 和路由规范化规则；
- indexer Phase 1.5 路由增强阶段；
- routemap adapter、缓存、降级和诊断；
- parser/separser/routemap 合并与去重逻辑；
- 全量/增量/golden/性能测试；
- 本文档及配置说明。

最终原则：先补齐 parser/separser 的框架能力并统一语义，再在 Phase 1.5 以项目级方式接入 routemap；routemap 不直接覆盖已有
parser 结果，也不直接绕过现有 synthesis、resolver 和 contract 流程。
