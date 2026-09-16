# 路由提取实现情况

> 状态核对：2026-09-16。未覆盖项是路线图，不代表当前功能承诺。

## 1. 分析范围

本文对比 `codeindex/_references/webapi` 中的参考实现，以及当前 `parser` 和 `codeindex/separser` 的路由提取能力。

状态定义：

- **已支持**：已有对应的基础路由提取能力。
- **部分支持**：基础形式已支持，但组合、跨文件或元数据能力不完整。
- **未实现**：当前没有对应的路由提取实现。

## 2. 未完整覆盖的路由方案

| 方案                           | 状态    | 当前缺口                                                                                                                                                                               |
|------------------------------|-------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Rust Actix-web               | 已支持   | 当前 parser 已覆盖属性宏、resource builder 和服务启动事实；复杂跨文件组合仍有限。[当前实现](../../parser/languages/rust/actix.go) |
| Go gorilla/mux               | 已支持   | 当前 parser 已覆盖 `Handle`/`HandleFunc`、`Methods`、`PathPrefix`、`Subrouter` 和参数基础场景。[当前实现](../../parser/languages/golang/gorilla_mux.go) |
| Go 高级静态解析                    | 部分支持  | Gin、Echo、Chi、Fiber、net/http 基础路由已有；但缺少常量/字符串拼接、条件分支、辅助函数跟踪、跨文件 router 传递和 struct field receiver。[参考实现](../_references/webapi/routemap/README.md)                                   |
| SST                          | 未实现   | 缺少 `infra/*.ts` 中 `.route("GET /path", ...)` 形式的基础设施路由。[参考实现](../_references/webapi/surface/src/extractors/sst.ts)                                                                 |
| Next.js Pages Router         | 部分支持  | `parser` 主要支持 App Router；`separser` 的文件路由支持不完整，缺少完整的 `pages/api` handler、`src/app`、`src/pages` 及方法推断。[参考实现](../_references/webapi/surface/src/extractors/nextjs.ts)                |
| Next Server Actions          | 未实现   | 缺少 `serveractions` 目录、`'use server'` 文件和导出函数动作入口提取。[参考实现](../_references/webapi/surface/src/extractors/server-actions.ts)                                                          |
| NestJS WebSocket             | 未完整实现 | 缺少 `@WebSocketGateway`、`@SubscribeMessage` 事件入口和 namespace 处理。[参考实现](../_references/webapi/surface/src/extractors/nestjs.ts)                                                       |
| NestJS code-first gRPC       | 部分支持  | proto 和常规 gRPC 已有，缺少 `@GrpcMethod`、`@GrpcStreamMethod`。[参考实现](../_references/webapi/surface/src/extractors/nestjs.ts)                                                              |
| Connect RPC                  | 未完整实现 | proto/gRPC 基础能力已有，缺少 Connect toolchain/transport 识别。[参考实现](../_references/webapi/surface/src/extractors/grpc.ts)                                                                   |
| FastAPI WebSocket            | 已支持   | 已提取 `@app.websocket()` 事实；动态路径仍可能降级。 |
| FastAPI `api_route`          | 已支持   | 已支持 `methods=[...]` 的方法展开。 |
| Flask 多方法路由                  | 已支持   | 已支持 `methods=[...]`；无法确定方法时才使用 `ANY`。 |
| Django URL 组合                | 部分支持  | 直接 `path`、`re_path`、`url` 已支持，缺少 `include()` 的跨模块前缀合并。[当前实现](../../parser/languages/python/django.go)                                                                              |
| Django REST Framework        | 已支持   | 已覆盖 ViewSet 注册和基础 CRUD 路由；复杂 action/组合仍有限。[当前实现](../../parser/languages/python/drf.go) |
| Django Channels WebSocket    | 已支持   | 已提取 `websocket_urlpatterns` 基础事实。 |
| Rails 完整路由 DSL               | 部分支持  | 目前主要是简单 `resources`、HTTP 动词和 `match`；缺少准确 REST 动词、`namespace`/`scope`、`member`/`collection`、`root` 和路由绑定。[当前实现](../separser/codescan/handlerbind.go)                               |
| Laravel 路由组                  | 部分支持  | 基础 `Route::xxx`、`resource`、`group` 已有，缺少完整嵌套 prefix、`routes/api.php` 自动 `/api` 前缀以及 middleware/controller group 语义。[参考实现](../_references/webapi/surface/src/extractors/laravel.ts) |
| Azure Functions HTTP Trigger | 已支持   | 当前 C# parser 已提取显式 `[HttpTrigger(..., Route="...")]` 入口。[当前实现](../../parser/languages/csharp/aspnet.go) |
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

1. Go 高级静态解析的常量、动态路径和跨文件边界；
2. Next.js Pages Router、SST 和 Server Actions；
3. NestJS code-first gRPC、Connect RPC；
4. Rails、Laravel、Django 组合路由和完整元数据；
5. OpenAPI/Swagger 参数、认证和规范文件发现。

## 5. 接入注意事项

`routemap` 是项目级、跨文件解析器，而当前 `parser` 和 `separser` 主要承担单文件解析。当前 `codeindex` 将其作为可选 Go
路由增强阶段：

```text
parser/separser 文件级事实
        +
routemap 项目级高级事实
        ↓
统一 RouterFact、去重、handler 绑定和 contract 生成
```

当前实现保留 parser 已确认结果，使用 routemap 补充跨文件 handler、middleware、条件分支、confidence 和诊断信息，避免重复生成路由节点。

## 6. 实现与验收方案

本节及后续章节同时包含已落地实现和后续验收规则；标记为“当前实现”的内容代表现状，未标记内容代表验收或后续完善方向。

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

## 7. Parser/separser 能力与后续完善路线图

### 7.1 已完成的高价值框架能力

以下能力已经接入当前 parser/separser，不应再按新增能力重复实施：

- Go `gorilla/mux`：`Handle`、`HandleFunc`、`Methods`、`PathPrefix`、`Subrouter`；
- FastAPI WebSocket 与 `api_route(methods=[...])`；
- Flask 多方法路由；
- Actix-web resource 路由；
- Django REST、Django Channels；
- NestJS WebSocket Gateway 与 code-first gRPC；
- Azure Functions HTTP Trigger；
- Next.js `src/pages`、`src/app` 和 Pages API 的基础识别。

更完整的支持边界以本文第 2 节为准。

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

## 8. 路由事实模型验收规则

统一检查 `parser/basetypes.RouterFact` 的以下字段：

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

## 9. 当前接入：indexer Phase 1.5 routemap

### 9.1 插入位置

当前 `parseFileBatch` 完成后，parser/separser 结果已通过文件级 synthesis 写入图；随后在
`Phase2EnrichGraph` 之前执行项目级路由增强。

对应流程位置：

- 文件解析：[phase_1_parse.go](../indexer/phase_1_parse.go)；
- 全量解析完成：[indexer.go](../indexer/indexer.go)；
- Phase 2：[phase_2_enrich.go](../indexer/phase_2_enrich.go)；
- Phase 3：[phase_3_resolve.go](../indexer/phase_3_resolve.go)。

当前实现：

```text
Indexer.enrichRouteMap(ctx, absRoot, relPaths)
```

### 9.2 输入边界

复用 indexer Phase 0 已生成的：

- repository context；
- module root；
- 文件列表；
- build 配置；
- project/repository ID。

不重新发现 `go.mod`，不重复执行 module 扫描。

`enrichRouteMap` 使用 Phase 0 的 module index 得到 Go module 根目录，再调用
`routemap.ExtractRoutes`；外部依赖的包加载仍由 routemap 负责。失败只记录诊断，
不阻塞主索引。

### 9.3 当前组件

```text
codeindex/indexer/route_map.go
codeindex/indexer/route_map_facts.go
```

`route_map.go` 负责调用外部 routemap、模块遍历和非阻塞错误处理；
`route_map_facts.go` 负责把 routemap 结果转换为 scoped RouterFact、事件、契约和边。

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

## 当前已完成实施项

当前代码已完成实施：

- parser：Gorilla mux、FastAPI WebSocket/API methods、Flask methods、Actix resource、Django REST、Django Channels、Azure
  Functions HTTP Trigger、NestJS WebSocket Gateway。
- separser：Gorilla mux fallback、Next.js `src/pages`/`src/app` 与 Pages API 单方法推断、NestJS code-first gRPC provider。
- codeindex：`enrichRouteMap` 已接入，复用 Phase 0 module/path 扫描，支持 `off/auto/force`，并保留 parser 已确认事实；增量重建也会执行该阶段。

## 14. 当前交付与后续验收

- 非 routemap 框架路由实现及测试；
- 统一 RouterFact 和路由规范化规则；
- indexer Phase 1.5 路由增强阶段；
- routemap 适配、降级和诊断；
- parser/separser/routemap 合并与去重逻辑；
- 全量/增量/golden/性能测试；
- 本文档及配置说明。

剩余未覆盖的框架能力仍按第 2 节路线图推进。当前原则是：routemap 不直接覆盖已有
parser 结果，也不绕过现有 synthesis、resolver 和 contract 流程。
