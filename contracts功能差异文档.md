# contracts 包功能差异分析与优化计划

> 对比基准: `gortex-0.57.0/internal/contracts` (127 文件) vs `codeindex/contracts` (94 文件)
>
> codeindex 缺失 **38 个文件** 的功能，涵盖 10+ 框架支持、跨语言消费端检测、架构级插件系统等。

---

## 一、缺失功能清单（按优先级）

### P0 — 核心能力缺失

#### 1. 跨语言 HTTP 客户端库检测
**缺失文件**: `http_client_libs.go` (1031 行)

| 语言 | 支持库 | 检测机制 |
|------|--------|----------|
| Python | `requests`, `httpx`, `aiohttp`, `urllib3` | AST import 解析 + 变量类型推断 |
| Rust | `reqwest` | `use` 声明解析 + 构造函数推断 |
| Ruby | `Faraday`, `HTTParty`, `Net::HTTP`, `RestClient` | `require` 解析 + 变量绑定 |
| PHP | `Guzzle` | `use` 声明 + `new Client()` 检测 |
| Java | `OkHttpClient`, `RestTemplate`, `WebClient` | import 解析 + 变量声明类型匹配 |
| Kotlin | 同上 (JVM 共享) | 同上 |
| Scala | `sttp` | import 解析 + builder 值匹配 |

**影响**: 目前 codeindex 的 HTTP 消费者检测仅覆盖 JS/TS `fetch`/`axios` 和 Go `http.Get`，主流程语言的客户端调用完全无法识别。

**工作量估算**: ~1200 行，需为每种语言编写 grammar-specific adapter

#### 2. 端点参数解析器 (Endpoint Resolution)
**缺失文件**: `endpoint_resolve.go` (278 行)

支持三种参数形式的解析：
- **字符串字面量** — 直接解引号
- **const 标识符** — 通过图数据库跨文件查找常量值，同文件定义优先，否则要求全仓库唯一值
- **复合字面量** — 如 `&sqs.SendMessageInput{QueueUrl: q}` 提取端点字段

**影响**: 主题/队列/路由路径的 const 引用无法解析，AWS SDK 调用场景完全遗漏。

**工作量估算**: ~280 行核心逻辑 + 图查询接口适配

#### 3. 文件系统路由 (File-based Routing)
**缺失文件**: `http_filebased.go` (382 行)

现代前端框架（Next.js App Router、SvelteKit、Nuxt、Remix）的路由由**文件路径**决定，而非代码内容：

```
app/users/[id]/page.tsx  →  GET /users/{id}
app/api/users/route.ts   →  GET /api/users
src/routes/+page.svelte  →  GET / (SvelteKit)
```

支持 `page.tsx`、`route.ts`、`layout.tsx` 等入口检测，以及 `export async function GET/POST` 导出方法解析。

**影响**: 大量现代前端项目的路由完全不可见。

**工作量估算**: ~400 行

#### 4. 路由守卫 (Route Guard)
**缺失文件**: `routeguard.go` (23 行，核心在 `internal/routeguard`)

判断字符串是 HTTP 路径还是文件系统/配置文件路径：
- `/api/users` → HTTP 路由 ✅
- `/etc/passwd` → 文件系统路径 ❌
- `/static/main.js` → 静态资源 ❌

**影响**: 减少 HTTP 消费者误报，避免将静态资源引用、配置文件路径误判为 HTTP 调用。

**工作量估算**: ~100 行（核心判断逻辑需移植 `internal/routeguard`）

---

### P1 — 框架覆盖扩展

#### 5. Django 路由
**缺失文件**: `http_django.go` (278 行)

Django `urlpatterns` 三种路由形式：
- `path('blog/', include('blog.urls'))` — 子路由挂载
- `re_path(r'^users/(?P<id>\d+)/$', view)` — 正则路由
- `path('users/<int:id>/', View.as_view())` — 路径转换器

支持 `View.as_view()` 类视图 handler 解析。

**工作量估算**: ~280 行

#### 6. Rust 路由
**缺失文件**: `http_rust.go` (205 行)

- Axum: `.route("/users", get(list).post(create))` — 链式多方法
- Actix: `web::resource("/users").route(web::get().to(list))`
- Actix `web::scope("/api")` 前缀拼接

**工作量估算**: ~200 行

#### 7. Express 对象路由
**缺失文件**: `http_express_objects.go` (156 行)

- Fastify/Hapi: `server.route({ method: 'GET', url: '/users', handler: fn })`
- Express 链式: `app.route('/users').get(list).post(create)`

**工作量估算**: ~160 行

#### 8. NestJS 微服务 + 路由模块
**缺失文件**: `nest_microservice.go` (90 行) + `nest_router.go` (219 行)

- `@MessagePattern('cmd')` / `@EventPattern('event')` 消息处理
- `RouterModule.register([{ path: 'api', module: X }])` 跨文件路由前缀（需要图遍历）

**工作量估算**: ~300 行

#### 9. tRPC 框架
**缺失文件**: `trpc.go` (414 行)

TypeScript 端到端 RPC 框架：
- Provider: `createTRPCRouter({ getUser: publicProcedure.query(...) })`
- Consumer: `trpc.user.getUser.useQuery()`
- 合约 ID: `trpc::<router>.<procedure>`

**工作量估算**: ~400 行

#### 10. Handler 绑定系统
**缺失文件**: `http_handler_bind.go` (461 行)

后台框架的 Controller-Action 绑定：
- Laravel: `[UserController::class, 'index']` → `UserController.index`
- Rails: `to: 'users#index'` → `UsersController.index`
- Spring/JAX-RS/ASP.NET: 注解上方 forward scan 找方法名

**工作量估算**: ~460 行

---

### P2 — 特定场景框架

| 功能 | 文件 | 工作量 | 说明 |
|------|------|--------|------|
| C# ASP.NET 路由 | `http_csharp.go` | ~200 行 | `[Route("api/[controller]")]` 前缀拼接 |
| Play Framework | `http_play.go` | ~120 行 | `conf/routes` 文件解析 |
| Spring 配置键 | `spring_config.go` | ~260 行 | application.yml 配置键 + @Value 解析 |
| Drupal 路由 | `http_drupal.go` | ~100 行 | `*.routing.yml` 解析 |

---

### 架构改进

#### 16. Framework Registry（插件架构）
**缺失文件**: `framework_registry.go` (256 行)

**现状**: codeindex 所有路由提取逻辑硬编码在 `http.go` 中，新增框架需修改核心文件。

**目标**: 可插拔的 `FrameworkRoutePass` 注册机制：

```go
func init() {
    RegisterFrameworkRoutePass(&routePass{
        name: "django",
        langs: []string{"python"},
        detect: func(fp string, src []byte) bool { return djangoRouteCallRE.Match(src) },
        run: func(h *HTTPExtractor, ctx *RouteExtractCtx) []Contract {
            return h.extractDjangoRoutes(...)
        },
    })
}
```

每个框架独立文件、独立 `init()` 注册，crash-isolated（一个框架 panic 不影响其他）。

#### 17. Contract 结构增加 ProjectID 字段
详见本文第四节。

---

## 二、与 gortex 已有功能的对齐清单

### 已有功能（codeindex 已实现）
- ✅ HTTP 路由 regex 提取（多语言）
- ✅ gRPC 服务检测
- ✅ GraphQL Schema 提取
- ✅ EnvVar 提取
- ✅ OpenAPI 规范提取
- ✅ Topic/Queue 提取
- ✅ WebSocket 提取
- ✅ Schema Shape 提取（多语言）
- ✅ Matcher（合约匹配器）
- ✅ Validator（跨仓库校验）
- ✅ Prefilter（性能预过滤）
- ✅ Wrapper inlining（包装器内联）
- ✅ bodyfacts（请求/响应体推断）
- ✅ StoreAwareExtractor 接口

### 部分对齐
- ⚠️ topics.go：缺少 `topics_struct_go.go` 的 Go AST 增强（AWS SDK struct 端点）

### 完全缺失（见上文 P0-P2）

---

## 三、项目级别 ID 隔离说明

### 背景

在跨仓库/跨模块分析中，两个不同的项目可能定义**完全相同的路由路径**。如果没有项目级别的隔离，provider 和 consumer 的匹配会错误地跨项目配对。

### 场景举例

```
==========================================
场景：同一个工作空间下的两个项目
==========================================

Workspace: "myapp"

Project A: "user-service" (用户服务)
  ├── POST /api/auth/login         → provider (用户登录)
  └── GET  /api/users/{id}         → provider (获取用户)

Project B: "admin-service" (管理后台)
  ├── POST /api/auth/login         → consumer (调用用户服务登录)
  └── GET  /api/users/{id}         → consumer (调用用户服务查询)
```

### 没有 ProjectID 时的行为（codeindex 当前状态）

```
匹配四元组: (Workspace="myapp", Project=<空>, ID, Role)

POST /api/auth/login (provider, user-service)
POST /api/auth/login (consumer, admin-service)
  → ❌ 匹配成功，标记为 CrossRepo: true

GET /api/users/{id} (provider, user-service)
GET /api/users/{id} (consumer, admin-service)
  → ❌ 匹配成功，标记为 CrossRepo: true
```

**问题**: 虽然配对在逻辑上是对的（admin-service 确实调用了 user-service），但分析工具**无法区分**以下两种情况：
- 故意的跨服务调用（上例）
- 无意的同名路由冲突（两个独立服务定义了同路径但无调用关系）

### 有 ProjectID 时的行为（gortex 行为）

```
匹配四元组: (Workspace="myapp", Project, ID, Role)

POST /api/auth/login (provider,  Project="user-service")
POST /api/auth/login (consumer,  Project="admin-service")
  → ✅ 匹配成功 (不同项目！) → 标记为 CrossProject: true

GET /api/users/{id} (provider,  Project="user-service")
GET /api/users/list  (consumer, Project="user-service")
  → ✅ 匹配成功 (同项目) → 标记为 IntraProject: true

/health (provider, Project="user-service")
/health (provider, Project="admin-service")
  → ❌ 不匹配 (不同项目，都是 provider，不配对)
```

### 典型应用场景

#### 场景 1: 同项目不同文件的 Provider-Consumer
```
Workspace="myapp", Project="user-service"

internal/handler.go:  router.GET("/users", listUsers)       → provider
internal/client.go:   http.Get("http://svc/users")          → consumer（同项目，配对 ✅）
```
→ 用于识别项目内部的内部调用闭环，发现可以内聚的代码。

#### 场景 2: 跨项目的 Provider-Consumer
```
Workspace="myapp", Project="user-service"
  handler.go: POST /api/auth/login → provider

Workspace="myapp", Project="admin-service"
  proxy.go:   fetch("/api/auth/login") → consumer
```
→ 跨项目匹配 = 故意的服务间依赖，用于生成服务拓扑图。

#### 场景 3: 同名路由不同项目 → Orphan
```
Workspace="myapp", Project="user-service"
  POST /api/auth/login → provider (有 consumer？没有，因为同项目的 consumer 为空)

Workspace="myapp", Project="admin-service"
  POST /api/auth/login → consumer (没有同 project 的 provider)
```
→ 两个项目都变成 orphan，触发告警："user-service 的 login API 没有同项目调用者"；"admin-service 的 login 调用没有同项目提供者"。只有显式通过 `CrossProject` 标记的配对才认为是可信的跨服务调用。

#### 场景 4: 单体仓库多模块
```
Repository: "monorepo"
  Workspace="monorepo", Project="payment"
    app/payment/handler.go: POST /api/payments → provider
  
  Workspace="monorepo", Project="order"
    app/order/client.go:   fetch("/api/payments") → consumer
```
→ 单体仓库内跨模块依赖的可视化，帮助架构师发现不合理的模块间耦合。

### codeindex 当前缺失的影响

codeindex 的 `Contract` 结构只有 `WorkspaceID`，缺少 `ProjectID`：

```go
// codeindex 当前 (仅三元组)
type Contract struct {
    WorkspaceID string  // 工作空间
    // ⚠️ 没有 ProjectID
}

// 匹配逻辑: (Workspace, ID, Role)
```

```go
// gortex (四元组)
type Contract struct {
    WorkspaceID string  // 工作空间 (硬边界)
    ProjectID   string  // 项目 (软子边界)
}

// 匹配逻辑: (Workspace, Project, ID, Role)
```

**后果**:
1. 同一 workspace 下所有同路径合约都会配对，无法区分是故意依赖还是冲突
2. Orphan 检测失准：无法区分"真的没人调用"和"同 workspace 不同项目而已"
3. 无法生成跨项目依赖拓扑图

### 增加 ProjectID 的建议

```go
type Contract struct {
    // ... 现有字段 ...
    WorkspaceID string `json:"workspace_id,omitempty"` // 已有
    ProjectID   string `json:"project_id,omitempty"`   // 新增
    PkgName     string `json:"pkg_name,omitempty"`     // 现有 RepoPrefix 替代
}

func (c Contract) EffectiveProject() string {
    if c.ProjectID != "" {
        return c.ProjectID
    }
    return c.PkgName
}
```

匹配器逻辑相应改为四元组匹配，同时 `EffectiveWorkspace`/`EffectiveProject` 保持向后兼容（空值时 fallback 到 `PkgName`）。

---

## 四、优化优先级建议

```
Phase 1 (P0, 核心能力)
  ├── 端点参数解析器
  ├── 路由守卫
  ├── Framework Registry 架构
  └── ProjectID 字段 + 匹配器改造

Phase 2 (P0-P1, 框架覆盖)
  ├── 文件系统路由
  ├── 跨语言 HTTP 客户端检测
  ├── Handler 绑定系统
  └── Django 路由

Phase 3 (P1, 更多框架)
  ├── Rust 路由 + Express 对象路由
  ├── NestJS 微服务 + tRPC
  ├── Spring 配置键
  └── C# ASP.NET 路由

Phase 4 (P2, 长尾框架)
  └── Drupal + Play + Vapor 等
```