# 热点优化与 mgsastui 实施方案

## 1. 目标与范围

将现有 `risk_hotspots` 完善为可解释、稳定、可复用的代码热点能力，并在 `mgsastui` 中提供展示页面。

这里的“热点”表示值得优先查看的代码节点，不表示已经确认存在漏洞。安全规则、漏洞判定和严重性判断仍由 mgsast 负责。

本方案只覆盖热点计算、查询契约、mgsast 后端适配和前端展示，不包含以下文档已经覆盖的内容：

- `TODO/01-ExtractionResult去重索引.md`
- `TODO/02-共享FileFactIndex.md`
- `TODO/03-解析质量报告.md`
- `TODO/04-关系事实与证据分层.md`
- `TODO/06-生产级增量索引.md`

## 2. 当前实现上下文

热点基于当前 codeindex 图数据库动态计算，不使用独立的热点表。计算输入包括：

- 函数和方法节点；
- `CALLS` 调用边；
- 入口点及其可达调用关系。

当前评分公式为：

```text
score = 2 × fan_in + fan_out + 5 × entrypoint_reachable
```

其中：

- `fan_in`：被其他节点调用的数量；
- `fan_out`：调用其他节点的数量；
- `entrypoint_reachable`：是否从入口点可达。

当前能力已通过 codeindex 查询服务和 MCP 暴露，核心评分、稳定排序和 SQLite `NodeFanAggregator` 路径已经存在；尚未形成 mgsastui 的独立页面，也没有可靠的业务消费者反馈。因此第一阶段复用现有查询实现，优先完善契约和展示，不立即更换评分算法。

## 3. codeindex 热点能力优化

### 3.1 结果结构

直接升级结果契约，不保留旧版本兼容层。codeindex、MCP、mgsast、WebUI 和测试必须同步更新：

```text
node
score
fan_in
fan_out
entrypoint_reachable
factors[]
```

结果契约调整为：

```text
score_version
factor_details[]
generated_at
truncated
```

`factor_details` 建议包含：

```json
{
  "name": "fan_in",
  "value": 20,
  "weight": 2,
  "contribution": 40
}
```

`factors[]` 作为简短展示文本，`factor_details[]` 用于前端解释和后续扩展。旧调用方不再单独兼容，必须迁移到新契约。

### 3.2 评分和排序

第一版将现有公式标记为：

```text
score_version = "v1"
```

排序规则固定为：

```text
score DESC
node_id ASC
```

避免相同分数下结果抖动。暂不引入 PageRank、Betweenness、机器学习权重或安全规则匹配。

### 3.3 查询参数

在新契约基础上支持：

- `limit`；
- `workspace_id`、`repo_prefix`、`project_id`、`scope_id`（共同构成 scope）；
- `package`；
- `file`；
- `node_kind`；
- `entrypoint_only`。

查询结果应说明实际使用的范围、限制数量和是否因预算提前截断，避免将截断结果误认为完整排名。

### 3.4 codeindex 测试

补充以下测试：

- 无节点和无调用边；
- fan-in、fan-out 评分；
- 入口点可达性；
- 相同分数的稳定排序；
- 查询过滤和 `limit`；
- `truncated` 和 `score_version`；
- 新请求和响应字段完整性；
- MCP 返回结构。

## 4. mgsast 后端接入

### 4.1 复用 codeindex 实现

不要在 mgsast 或 WebUI 中复制热点评分算法。建议在 `mgsast/graphprov` 增加可选能力：

```text
GraphHotspotProvider
```

由 SQLite provider 复用 codeindex 查询服务，读取同一个图数据库。

调用关系：

```text
mgsastui
  ↓
mgsast/webui API
  ↓
GraphHotspotProvider
  ↓
codeindex query service
  ↓
codeindex SQLite 图数据库
```

如果 mgsast 与 codeindex 使用不同数据库，应明确数据库来源和只读访问方式。数据库不存在、未建立或能力不可用时，API 应按新契约返回可识别的空结果或能力提示，不直接返回 500；不保留旧接口或旧响应格式的兼容分支。

### 4.2 WebUI API

新增独立接口：

```text
GET /api/hotspots
```

入口可达性必须在请求 scope 内的完整函数/方法集合上计算，再应用文件、节点类型和 `entrypoint_only` 输出过滤；输出过滤不能改变图遍历起点。

建议参数：

```text
limit
scope
package
file
entrypoint_only
```

建议响应：

```json
{
  "hotspots": [],
  "score_version": "v1",
  "generated_at": "...",
  "truncated": false
}
```

独立接口可以避免改变现有 `/api/insights` 的语义。

## 5. mgsastui 页面

### 5.1 页面和导航

当前前端使用 `?view=xxx` 作为页面路由，因此在 `mgsast/webui/frontend` 新增“代码热点”页面，使用：

```text
?view=hotspots
```

本阶段不引入新的前端路由框架或独立 pathname 路由。

页面标题使用“代码热点”或“审计优先级”，不要使用“漏洞风险”。

### 5.2 页面内容

页面顶部显示：

- 当前图数据库状态；
- 评分版本；
- 返回数量；
- 是否截断；
- 计算时间。

主表格显示：

- 排名；
- 函数或方法名；
- 文件和行号；
- 总分；
- fan-in；
- fan-out；
- 入口可达性；
- 主要因素及贡献值；
- 查看图或调用关系操作。

### 5.3 筛选和跳转

支持：

- 分数排序；
- 入口可达筛选；
- 包、文件和节点名称筛选；
- 限制返回数量；
- 点击节点跳转现有图页面或调用关系页面。

必须处理加载中、空结果、数据库不可用、查询失败和截断提示。

Overview 页面可增加 Top 5 热点摘要，点击后进入完整热点页面。

## 6. 实施顺序

### P1：热点核心能力

1. 增加 `score_version` 和 `factor_details`；
2. 固定评分和排序行为；
3. 增加过滤参数和截断元数据；
4. 完善 codeindex 单元测试和契约测试；
5. 增加 `GraphHotspotProvider`；
6. 增加 `/api/hotspots`，并复用 SQLite provider 的现有读事务。

### P1：mgsastui 页面

1. 增加热点 API 类型；
2. 新增代码热点页面和导航，沿用 `?view=hotspots`；
3. 实现表格、筛选和因素解释；
4. 接入节点图谱或调用关系跳转；
5. 增加 Overview Top 5 摘要；
6. 完善加载、空状态和错误状态。

### 后续评估

未来根据实际消费者和性能数据评估是否需要缓存、分数归一化、更多结构因素或历史排名对比。

## 7. 验收标准

- `risk_hotspots` 继续基于 codeindex 图数据库工作；
- mgsastui 可以查看热点列表和详细因素；
- 前端能区分热点排序与漏洞结论；
- codeindex 和 mgsast 不维护两套评分算法；
- 点击热点可以进入已有代码图或调用关系页面；
- 数据库不可用时页面能够友好降级；
- 结果排序稳定，所有调用方均使用新契约；
- 核心计算、API 和页面状态均有测试覆盖。

## 8. 版本和迁移约束

- 本次直接替换热点请求和响应契约，不保留旧版本字段、旧接口或兼容适配层；
- codeindex、MCP、mgsast、WebUI 和全部测试必须在同一变更中完成升级；
- 不新增热点数据表，不执行数据库迁移；
- 旧调用方需要随本次变更同步升级，不作为验收对象。
