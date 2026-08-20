# 跨 repo 的消费者契约测试实施方案

## 1. 目标

支持以下跨 repo 契约匹配场景：

```text
repoA: http.Get("http://repoB/api/xxx")
repoB: ginRouter.GET("/api/xxx", handler)
```

解析后两端应使用同一个 HTTP Contract：

```text
http::GET::/api/xxx
```

resolver 在两个 repo 一起索引时生成唯一的 `EdgeMatches`，并将 `CrossRepo` 标记为 `true`。

## 2. 实施范围

### 2.1 HTTP 消费者解析

确认并完善 Go HTTP 客户端解析：

- `http.Get`；
- `http.Client.Get`；
- `http.NewRequest` 配合 `client.Do`；
- 静态 URL 的 HTTP 方法和路径提取。

默认方法应正确识别为 `GET`。URL 通过变量或运行时拼接、无法静态确定路径时，不强行生成可匹配契约。

### 2.2 Gin 提供者解析

确认并完善 Gin 路由解析：

- `router.GET("/api/xxx", handler)`；
- `router.POST` 等其他 HTTP 方法；
- `router.Group("/api")` 与子路由路径合并；
- 路径参数按照现有规则规范化。

路由最终应生成与 HTTP 消费者一致的协议类型、方法和规范化路径。

### 2.3 Contract 规范化

统一以下字段的生成规则：

- 协议类型：`http`；
- HTTP 方法：统一为大写；
- 路径：统一前导 `/`、Group 前缀和路径参数格式；
- 域名、仓库名不参与 Contract 匹配。

匹配条件为协议类型、HTTP 方法和规范化路径全部相同。仓库差异只用于设置 `CrossRepo`。

### 2.4 跨 repo resolver

确保两个 repo 通过 `MultiIndexer` 或等价的全局 resolver 一起处理：

```text
repoA consumer contract
        ↓ EdgeConsumes
全局 contract resolver
        ↑ EdgeProvides
repoB Gin provider contract
```

resolver 应：

1. 在全局契约集合中查找匹配的 provider；
2. 生成唯一的 `EdgeMatches`；
3. 对不同 `RepoPrefix` 的匹配设置 `CrossRepo=true`；
4. 不新增桥接节点或重复的 `MetaCrossRepo` 兼容信息；
5. 保持已有的同 repo 匹配行为。

## 3. 实施顺序

1. 清点现有 HTTP 客户端和 Gin 路由解析覆盖范围；
2. 修正 Contract ID、方法和路径的规范化差异；
3. 修正跨 repo resolver 的输入范围和去重逻辑；
4. 检查 `EdgeConsumes`、`EdgeProvides` 和 `EdgeMatches` 的生成链路；
5. 更新本方案及相关 graph 边缩减文档；
6. 提交并合并实现分支；
7. 合并完成后再新增跨 repo 消费者契约测试。

## 4. 暂不处理

- 不增加 HTTP/gRPC/GraphQL 等路由目标类型校验；
- 不支持无法静态提取路径的动态 URL；
- 不引入 `contract_bridge` 或 `EdgeBridges`；
- 不恢复已移除的 `EdgeOverrides`、`EdgeExecutesProcess` 和 `EdgeCrossRepo*` 常量；
- 本阶段不新增测试用例，测试在实现分支合并后补充。

## 5. 合并后的测试计划

测试代码在实现合并后编写，至少覆盖：

- 标准库 `http.Get` → Gin `GET` 的跨 repo 匹配；
- `http.Client.Get` → Gin `GET` 的匹配；
- `http.NewRequest` + `client.Do` 的静态 URL 匹配；
- Gin Group 前缀合并；
- HTTP 方法不同、路径不同或路径动态构造时不匹配；
- 匹配结果仅有一条 `EdgeMatches`；
- 跨 repo 匹配结果的 `CrossRepo=true`；
- 同 repo 匹配行为不回归。

验收时同时确认：

```text
consumer --Consumes--> contract <--Provides-- provider
consumer --Matches-------------------------> provider
```

且不存在重复的契约匹配边。
