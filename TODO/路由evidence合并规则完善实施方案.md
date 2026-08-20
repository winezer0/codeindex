# Evidence 合并规则完善实施方案

## 1. 背景

当前路由分析由两类来源共同产生结果：

- `parser`：基于 AST、import、构造函数、receiver 和框架 API 生成高置信度事实；
- `separser`：对解析失败、不完整或特殊文件提供正则和文本扫描兜底。

两类结果最终在 `codeindex/separser/synthesis` 中合并，再由 `resolver` 完成跨文件 router、prefix 和 handler 解析。

当前合并入口为 `synthesis.ExtractFile`，核心逻辑位于 `synthesis.mergeContracts`。现有实现已经能够按照 `resolved/candidate/dynamic` 合并路由结果，但仍存在以下问题：

1. 路由解析状态和证据来源没有分离；
2. parser 与 separser 结果的优先级不够明确；
3. 同一路由出现不同框架时可能按输入顺序保留结果；
4. 合并后通常只保留一个框架证据，审计时无法完整说明判断依据。

## 2. 目标

建立稳定、可解释、与输入顺序无关的 evidence 合并规则：

```text
parser AST evidence > separser fallback evidence
resolved > candidate > dynamic
```

两条排序维度必须独立：`resolved` 表示路由事实解析程度，不表示证据来源可信度。

本方案不新增全局统一框架检测函数，也不把所有语言解析集中到 `parser`。

## 3. 职责边界

```text
parser       产生单文件 AST evidence 和 RouterFact
separser     产生 fallback evidence 和候选 Contract
synthesis    归一化、合并和裁决 evidence
resolver     解析跨文件 router、prefix、handler
```

禁止以下行为：

- `resolver` 根据源码重新识别框架；
- `separser` 覆盖 parser 已确认的事实；
- `synthesis` 将 candidate 或 dynamic 事实直接生成确定的 `Provides`；
- 为了统一接口重复解析已经由 parser 解析过的源码。

## 4. Evidence 模型

### 4.1 来源

在 `parser/basetypes` 中增加统一的证据来源常量：

```text
ast       parser AST 或 AST 约束下的语言识别结果
fallback  separser 正则、文本或不完整源码兜底结果
```

建议新增字段：

```text
router_framework_origin
```

现有字段继续保留并复用：

```text
MetaFramework
MetaRouterFrameworkProof
MetaRouterResolutionState
MetaConfidence
```

### 4.2 RouterFact 扩展

`RouterFact` 增加证据来源字段，并在 `Meta()` 中写入统一 metadata：

```text
FrameworkOrigin
```

parser 生成的事实固定为 `ast`。

separser 生成的路由候选固定为 `fallback`，即使正则匹配路径完整，也不能因此覆盖 AST 证据。

### 4.3 证据优先级

定义可测试的优先级函数，不直接使用单一置信度数值：

```text
来源优先级：
ast       = 2
fallback  = 1

解析状态优先级：
resolved  = 2
candidate = 1
dynamic   = 0
```

比较顺序：

1. 来源优先级；
2. 解析状态优先级；
3. 证据强度或置信度；
4. 稳定的 proof 名称和文件位置作为最终确定性排序。

这样可以避免 `fallback + resolved` 错误覆盖 `ast + candidate`。

## 5. 合并规则

### 5.1 同一路由、同一框架

满足相同 Contract ID、类型、角色和文件范围时：

- 保留优先级最高的 framework、proof、origin 和 state；
- 合并 handler 候选，并去重且保持稳定顺序；
- 合并 middleware 和 diagnostics；
- 保留所有证据摘要，供调试和审计使用；
- 最终 confidence 取最高有效值，但不能改变来源优先级。

### 5.2 同一路由、不同框架

- AST 与 fallback 冲突：采用 AST，保留 fallback 为候选证据；
- 两个 AST 证据冲突：不静默选择，标记框架冲突；
- 两个 fallback 冲突：保留候选并标记框架冲突；
- 只有唯一、非动态、无冲突的 resolved 结果才允许生成确定 `Provides`。

新增诊断类型：

```text
framework_conflict
```

建议增加候选和证据集合 metadata：

```text
router_framework_candidates
router_framework_evidence_list
```

### 5.3 handler 冲突

保持现有规则：

- 唯一 handler：允许绑定并升级为 resolved；
- 多个 handler：清空确定性 SymbolID，记录 ambiguous 诊断；
- 无法解析 handler：记录 unresolved 诊断；
- 不因为框架证据更强而跳过 handler 歧义检查。

### 5.4 动态事实

动态路径、动态 router 或动态挂载继续保留为 Contract 候选，但：

- 不生成确定 `Provides`；
- 保留 `dynamic` 状态和诊断；
- 不允许 fallback 结果将其升级为确定事实；
- 后续 resolver 仅在获得明确跨文件证据后才能升级状态。

## 6. 代码实施位置

### 6.1 `parser/basetypes`

- 增加 evidence origin 常量和 metadata key；
- 扩展 `RouterFact`；
- 增加 framework conflict 诊断常量；
- 保持 `RouterFact.Meta()` 为 parser 和 separser 共用的序列化入口。

### 6.2 `parser/languages/*`

- 所有 parser 产生的 RouterFact 和 route event 写入 `ast` 来源；
- 不改变现有语言专用识别逻辑；
- 不新增跨语言聚合包。

### 6.3 `codeindex/separser/codescan`

- fallback Contract 和 RouterFact 写入 `fallback` 来源；
- 保留现有低置信度规则；
- 不再用单独的 confidence 表达证据来源。

### 6.4 `codeindex/separser/synthesis`

在现有 `contract_merge.go` 中拆分以下职责：

```text
contractKey             Contract 去重键
compareFrameworkEvidence 证据优先级比较
mergeFrameworkEvidence    框架证据合并
mergeRouteHandlers        handler 合并
mergeContractFacts        Contract 级合并
```

合并结果必须与输入顺序无关。

### 6.5 `codeindex/resolver`

- 继续消费 synthesis 的最终 metadata；
- 不增加框架识别逻辑；
- 保持现有 handler 唯一绑定、冲突诊断和 candidate 升级规则。

## 7. 测试方案

### 7.1 单元测试

- AST resolved 覆盖 fallback candidate；
- AST candidate 不被 fallback resolved 覆盖；
- 同框架证据合并 handler、middleware 和 proof；
- 不同框架冲突产生 `framework_conflict`；
- 动态事实不生成 `Provides`；
- 合并输入顺序变化时结果一致；
- 空 origin、未知 state 和缺失 confidence 的兼容行为。

### 7.2 框架样例

- Gin/Echo/Chi/Fiber 误判矩阵；
- Express/Fastify 混用；
- FastAPI/Flask 装饰器冲突；
- 相似 import 路径和 lookalike module；
- parser 识别成功、separser 同时产生候选的文件；
- 跨文件导出、挂载和 prefix 传播。

### 7.3 回归验证

```text
parser:   go test ./...
codeindex: go test ./...
```

同时检查：

- 确定路由数量没有异常增加；
- Provides 数量没有因 fallback 增加；
- parser 已确认的 framework 没有被覆盖；
- 原有跨文件 prefix、handler 和诊断测试全部通过。

## 8. 实施顺序

1. 增加来源、冲突诊断和 evidence metadata；
2. 更新 parser 的 RouterFact 和 route event；
3. 更新 separser fallback Contract；
4. 重构 synthesis 的 evidence 比较和合并；
5. 增加冲突、顺序无关和 Provides 防护测试；
6. 执行 parser、codeindex 全量验证；
7. 根据真实项目样例补充回归测试。

## 9. 验收标准

- parser AST 证据始终优先于 separser fallback；
- 证据来源和路由解析状态可以独立判断；
- 相同输入集合无论顺序如何，合并结果一致；
- 不同框架冲突不会静默丢失；
- candidate/dynamic 不会直接产生确定 `Provides`；
- handler 歧义不会被框架高置信度掩盖；
- 不新增 parser 与 codeindex 的循环依赖；
- 不引入全局统一检测函数和重复源码解析。

## 10. 非目标

- 不实现依赖安装或运行时框架检测；
- 不解决所有动态 import、代码生成和运行时插件问题；
- 不重写各语言现有框架识别器；
- 不把 resolver 的跨文件逻辑迁移到 parser；
- 不为了统一结果而删除 separser fallback。
