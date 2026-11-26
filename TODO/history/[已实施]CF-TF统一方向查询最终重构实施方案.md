# [已实施] CF/TF 统一方向查询最终重构实施方案

> 文档状态：全部阶段已完成并通过定向验收。

## 1. 最终语义

流规则只保留两种模式：

| Mode | 端点形态 | 查询方式 | 结果性质 |
| --- | --- | --- | --- |
| CF | Source-only | forward call Neighborhood | 探索 |
| CF | Sink-only | backward call Neighborhood | 探索；替代 SR |
| CF | Source + Sink | call PairPath | 双端验证 |
| TF | Source-only | forward taint Neighborhood | 探索 |
| TF | Sink-only | backward taint Neighborhood | 探索 |
| TF | Source + Sink | taint PairPath | 双端验证 |

规则约束：CF/TF 的 `sources`、`sinks` 至少一侧非空；删除 SR，不保留运行时兼容。现有 SR 规则直接迁移为 Sink-only CF。

定位约束：

- CODE：正则命中 → `codeanchor` → Node → 图查询；禁止在图发现阶段二次执行源码正则。
- NODE：节点模式 → Node → 图查询。
- CODE/NODE 不混合解释。

WebUI Flow Search 不加载规则目录，不使用 `rule_name` 或全局 Source/Sink matcher：单端执行 Neighborhood，双端执行 PairPath。

## 2. 包职责与依赖方向

```text
scanengine/regexscan ──CODE──> codeanchor ──> graphprov
scanengine/pathmatch ──NODE──> flowresolve ──> graphprov
webui ───────────────────────> flowresolve ──> graphprov
```

- `codeanchor`：代码范围到多 Node 候选。
- `flowresolve`：已知根节点到 TF 值端点、槽位和 Carrier；不读取规则目录。
- `graphprov`：PairPath、Neighborhood 和图证据契约。
- `pathmatch`：Rule 端点形态分派和 Finding 生成。
- `webui`：用户输入、HTTP DTO 和结果投影；不解释 Rule。

## 3. 分阶段实施状态

### 阶段 0：建立实施基线

状态：已完成。

- [x] 创建独立实施文档。
- [x] 固化 CF/TF 三种端点形态与严格 CODE/NODE 边界。
- [x] 明确不新增 `flowquery`、adapter 或规则绑定字段。

### 阶段 1：统一 Rule Mode、校验与规则迁移

状态：已完成。

- [x] 删除 `ModeSR` 及其执行分派、统计和显示语义。
- [x] CF/TF 改为 Sources/Sinks 至少一侧非空。
- [x] 现有 SR 规则迁移为 Sink-only CF。
- [x] 增加规则校验和计划归一化测试。

实施记录：`scanengine/rule` 定向测试通过；`ModeSR` 枚举和非文档代码引用已删除。

### 阶段 2：实现 CF/TF 三形态图查询

状态：已完成。

- [x] Source-only 使用 forward Neighborhood。
- [x] Sink-only 使用 backward Neighborhood。
- [x] 双端继续使用 PairPath。
- [x] 单端结果标记为探索证据，不升级为漏洞确认。

实施记录：`pathmatch.Executor` 现按端点形态分派；CF Sink-only 复用原反向调用查询，TF 单端使用带值槽约束的 Neighborhood。`scanengine/pathmatch` 定向测试通过。
- [x] 保持预算、Scope、Confidence、截断和 gap 传播。

### 阶段 3：收紧 CODE 与 TF 端点归一化

状态：已完成。

- [x] 删除 `codeEndpointMatcher` 和节点源码二次正则。
- [x] CODE 多候选只由 textsearch + codeanchor 产生。
- [x] `DiscoverSources/DiscoverSinks` 只解析当前角色的值端点，不猜测规则另一侧。
- [x] 修复多 Root 和多代码位置的独立证据传播。

实施记录：CODE 单端和双端现在都经过 `textsearch -> codeanchor -> flowresolve -> pathmatch`；TF 发现只根据 `returns_to/arg_of` 角色边和语言筛选值端点，不再用规则文本对图节点二次匹配。定向测试通过。

### 阶段 4：移除 WebUI 规则依赖

状态：已完成。

- [x] 删除 Flow Search 的 `rule_name`。
- [x] 删除 `flowDiscoveryMatcher` 和全局 matcher。
- [x] Source-only/Sink-only 只做单端图探索。
- [x] 双端只使用用户显式端点。
- [x] 保留 `/api/codegraph/sinks` 作为显式选择器，不隐式接入流搜索。

实施记录：Flow Search 请求已移除 `rule_name`；Source-only 不再发现或猜测 Sink，Sink-only 只对显式 Sink 做反向归一化和探索。`webui` 定向测试通过。

### 阶段 5：统一 Endpoint 并删除重复入口

状态：已完成。

- [x] 以 `flowresolve.Endpoint` 作为公共端点基础模型。
- [x] 删除重复 candidate DTO 和仅服务旧路径的包装。
- [x] 合并重复槽位推导入口。
- [x] 再次检查是否存在第二套调用流/数据流基础设施。

实施记录：`pathmatch.ResolvedEndpoint` 改为组合 `flowresolve.Endpoint` 并仅补充扫描证据模板；删除 WebUI 未使用的 Source/Sink candidate 包装、规则绑定推导和重复槽位推导。查询底层仅保留 `graphprov` 的 PairPath/Neighborhood 契约，Rule 与 WebUI 只保留各自编排层。

### 阶段 6：文档与验收

状态：已完成。

- [x] 更新调用流搜索与安全审计原理文档。
- [x] 更新 `implementation-notes.md`。
- [x] 定向 Go 单元测试。
- [x] 前端测试。
- [x] SQLite + HTTP E2E 回归。
- [x] 检查包依赖、循环依赖、文件行数和包文件数量。

验收记录：

- Go 定向测试通过：`scanengine/rule`、`flowresolve`、`pathmatch`、`regexscan`、`engine`、`auditflow/scan`、`graphprov/sqlite`、`webui`。
- 前端 31 个测试文件、177 个测试通过。
- `MGSAST_HTTP_E2E=1` 的 `TestHTTPGoSecCodeE2E` 通过。
- `go list ./...` 成功枚举 191 个包，未发现循环依赖。`graphprov`/`codeanchor`/`flowresolve` 分别为 24/6/8 个直接文件。
- 复核后 CF Sink-only 已合并到统一 Neighborhood，旧 Sink Reverse 查询实现已删除。
- 单端探索 Finding 不再进入安全审计 Candidate；多 Root 与 TF 多代码位置均有独立回归。
- `flow_multi.go` 中依赖隐式 Sink 的死分支已删除，文件恢复到 400 行以内。

## 4. 验收标准

1. CF/TF 均支持 Source-only、Sink-only 和双端查询。
2. 单端查询不猜测另一侧、不读取其他规则、不产生漏洞确认。
3. WebUI Flow Search 不加载 RuleCatalog。
4. CODE 不对图节点源码二次执行规则正则。
5. 多 Root、多锚点证据独立保留。
6. SR 已完全迁移为 Sink-only CF，代码和规则中不再存在 ModeSR。

## 5. 2026-09-22 复核收口

- [x] CF Sink-only 迁移到统一 `SearchResolvedNeighborhood`，删除旧 Sink Reverse 查询和 enrichment 实现。
- [x] `execution_only` 且未证明 Source 的单端探索不再映射为安全审计 Candidate。
- [x] 端点发现以 `RootID + EndpointID + slots` 保留多 Root provenance。
- [x] TF CODE 以“节点+槽位+代码位置”去重，不同代码位置独立传播。
- [x] 删除 WebUI Source-only 的隐式 Sink 死分支，`flow_multi.go` 降至 391 行。
- [x] 增加多 Root、多代码位置、CF Sink-only 探索状态和审计隔离回归。
- [x] Go 定向包、SQLite、HTTP E2E 及前端 31/177 项测试通过。
7. 双端 `http::GET::/unsafe/dig → os/exec.Command` 回归继续通过。

## 6. Finding 查询上下文收口（2026-09-22）

状态：已完成。

- [x] `Finding` 新增 `RootID`，记录触发端点发现的原始图节点；它与实际参与查询的 Endpoint ID 分离。
- [x] `Finding` 新增 `QueryShape`：`pair`、`source_only`、`sink_only`。
- [x] PairPath 由单值 ID 映射改为多上下文映射，同一 Endpoint ID 对应多个 Root 时逐个生成 Finding。
- [x] CODE 经 `codeanchor -> flowresolve` 后继续传播 RootID，避免值端点归一化后丢失代码根上下文。
- [x] Engine 原始去重与路径保留共同消费 `RootID + QueryShape`，不同查询根或查询形态不再互相覆盖。
- [x] 审计映射只根据 `QueryShape` 识别单端探索，不再借用 `execution_only` 推断业务语义；Pair Finding 的 RootID 映射为 Candidate `graph_root_id`。
- [x] 保留图查询返回的真实 `EvidenceStatus`；0-hop 单端结果标记为 `candidate`，不伪造执行路径。
- [x] 新增多 Root PairPath、单端 QueryShape、Engine 去重及审计 Root 映射回归。

本阶段刻意未增加 `Exploration bool` 或 `RootNode`：`QueryShape` 已足够表达单端/双端语义，`RootID` 已足够提供稳定关联，避免重复状态和大型节点快照。

## 7. 实施记录

### 2026-09-21

- 创建文档并开始实施。
- 当前工作树已有用户和前序任务变更；实施仅修改本方案相关文件，不回退其他改动。
