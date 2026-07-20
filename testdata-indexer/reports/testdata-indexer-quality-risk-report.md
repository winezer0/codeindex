# testdata-indexer 质量风险分析报告

生成日期：2026-07-20

## 1. 当前结论

- `testdata-*-indexer-resolved.edges.json` 当前已无 `UNRS::` 残留，未解析边数量不再是第一优先级问题。
- resolved edge 报告已输出 `confidence` 字段，可继续做低置信度分层分析。
- 后续优先级应转向 `origin/tier` 风险：`text_matched`、`speculative`、高占比 `ast_inferred`。

## 2. 风险边统计

| 风险类型 | 数量 | 主要语言 | 优先级 |
| --- | ---: | --- | --- |
| `text_matched` | 16 | Go、JS、Java、C++、TypeScript、Rust | P0 |
| `speculative` | 2 | Go | P0 |
| `ast_inferred` | 279 | Go、C、Java、Rust、C++、TypeScript | P1 |
| `confidence_raw=0` | 661 | 全部语言 | P1 |
| `confidence_effective=0` | 0 | 无 | 已完成 |

## 3. P0 问题

### 3.1 text_matched 边需要逐条归类

当前 `text_matched` 边不一定都是错误，但它们代表 resolver 使用文本匹配完成绑定，缺少类型或作用域强约束。

优先检查样例：

| 语言 | 边类型 | 文件:行 | 风险说明 |
| --- | --- | --- | --- |
| C++ | `calls` | `cmd_exec/InterfaceImpl.cpp:5` | `run -> VulnParent.exec` 依赖文本匹配，需确认是否应由继承/成员类型解析产生 |
| Java | `calls/arg_of/returns_to` | `cmd_exec/InterfaceImpl.java:9` | `InterfaceImpl.run -> VulnParent.exec` 仍为文本匹配，需确认继承链是否显式表达 |
| JS/TS | `calls/arg_of` | `FuncCall.js/ts` | 动态语言通过文本匹配绑定 `exec/run`，需增加断言区分可接受与误绑 |
| Go | `calls` | `main.go:16/19` | `ResponseWriter.Write` builtin 绑定为文本匹配，应评估是否升级为 builtin/typed receiver 解析 |
| Rust | `reads` | `cmd_exec/interface_impl.rs:10` | 字段读取文本匹配，需确认结构体字段作用域是否可显式解析 |

### 3.2 speculative 边需要硬断言

Go 当前有 2 条 `speculative` `references` 边，均为 `main -> execHandler`。

处理建议：

- 若它们代表框架入口或路由注册推断，应改为更明确的 `framework_entry` 或 contract 匹配边。
- 若只是弱补边，应在报告中单独分类，避免被误认为确定引用关系。

## 4. P1 问题

### 4.1 resolved 报告 confidence 填充值不足

当前 1024 条 resolved edge 已全部输出 `confidence`、`confidence_raw`、`confidence_effective` 和 `confidence_source` 字段。

最新统计：

- `confidence_effective` 覆盖：1024/1024。
- `confidence_effective=0`：0。
- `confidence_raw=0`：661。
- `confidence_source=origin_derived`：661。
- `confidence_source=raw`：363。

优化建议：

- 增加统计：按语言、边类型、origin、tier、confidence 区间聚合。
- 对 `confidence_raw=0` 且 `origin` 非空的边，报告层已按 `EdgeTierScore(origin, kind)` 生成 `confidence_effective`，避免把“未填值”误读为“低置信”。
- 后续生产侧可逐步补齐 raw confidence，但查询/报告分析应优先使用 `confidence_effective`。
- 将 `text_matched/speculative` 自动列入风险样例，不依赖人工 grep。

### 4.2 ast_inferred 需要按边类型分桶

`ast_inferred` 中很多是可接受的结构推断，例如 `typed_as`、`returns`、`imports`。不应简单视为缺陷。

优先分桶：

- 可接受：基础类型、返回类型、import 结构推断。
- 需增强：`calls`、`arg_of`、`returns_to`、`value_flow`。
- 需降级或标记：缺少调用点、缺少 receiver/type 约束的推断。

## 5. 建议执行顺序

1. P0：为 `text_matched` 和 `speculative` 边增加质量断言与白名单分类。
2. P1：为 `confidence_raw=0` 的结构边继续补充生产侧原始分值，报告侧已经完成展示分值派生。
3. P1：生成自动化 weak-origin 报告，替代人工筛查。
4. P2：按语言修复真实弱点，优先 C++/Java 继承调用、Go builtin receiver、JS/TS 动态调用数据流。

## 6. 已落地的质量门

- `TestIndexer_MultiLanguage_DeltaEdges` 和 `TestIndexer_TestdataGo_DeltaEdges` 已接入 resolved-edge 质量预算。
- 当前质量门要求 resolved 边的 `From/To` 不包含 `UNRS::` 或 canonical unresolved target。
- 当前质量门限制 `text_matched` / `speculative` 数量不超过本报告记录的语言预算；后续优化应降低预算，而不是扩大预算。
- resolved edge 报告已通过报告 DTO 输出 `confidence` 字段；下一步重点是处理 `confidence=0` 的结构边展示语义。
- resolved edge 报告已通过报告 DTO 输出 `confidence_raw` / `confidence_effective` / `confidence_source`。质量门要求 `confidence_effective > 0`。

## 7. 已落地的自动摘要

- `TestIndexer_MultiLanguage_DeltaEdges` 和 `TestIndexer_TestdataGo_DeltaEdges` 现在生成 `testdata-*-indexer-quality.json`。
- 每个质量摘要包含 `confidence_sources`、`confidence_buckets`、`origins`、`tiers`、`raw_zero`、`effective_zero` 和 `weak_samples`。
- 当前用于后续优化的主要入口是 `weak_samples`，它直接列出 `text_matched` / `speculative` 边样例，避免继续依赖人工 grep。
