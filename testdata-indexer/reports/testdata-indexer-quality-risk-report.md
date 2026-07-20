# testdata-indexer 质量风险分析报告

生成日期：2026-07-20

## 1. 当前结论

- `testdata-*-indexer-resolved.edges.json` 当前无 `UNRS::` 残留，未解析端点不再是第一优先级问题。
- resolved edge 报告已输出 raw `confidence` / `confidence_raw`，并额外输出仅供查看和排序的 `origin_score` / `origin_score_source`。
- Go `callback_candidate` 已从 `speculative` 调整为 `ast_inferred`，Go `speculative` 预算为 0。
- Go `http.ResponseWriter.Write` 已升级为 `source=std`、`origin=ast_resolved` 的 typed receiver 解析，Go `text_matched` 预算为 0。
- Java/C++ `InterfaceImpl.run -> VulnParent.exec` 继承裸调用已升级为 `ast_resolved`，Java/C++ `text_matched` 预算为 0。
- 当前 supported testdata 语言的 `text_matched` / `speculative` 弱来源预算均已清零。

## 2. 风险边统计

| 风险类型 | 数量 | 主要语言 | 优先级 |
| --- | ---: | --- | --- |
| `text_matched` | 0 | 无 | 已处理 |
| `speculative` | 0 | 无 | 已处理 |
| `origin_score=0` | 0 | 无 | 已处理 |
| `confidence_raw=0` | 约 665 | 全部语言 | 信息项 |

## 3. P0 问题

### 3.1 text_matched 已清零

| 语言 | 数量 | 处理说明 |
| --- | ---: | --- |
| JS | 0 | 成员调用保留 receiver 元数据，resolver 可用局部构造/实例化类型提升弱边 |
| TypeScript | 0 | 同 JS，动态成员调用不再依赖纯文本匹配 |
| Rust | 0 | `self.field` 字段读取命中结构体字段节点时输出 `ast_resolved` reads |

### 3.2 Go/Java/C++ 弱边已处理

处理结果：

- `parser/languages/langutils.EmitFnValueCandidates` 将函数值回调引用 origin 从 `speculative` 改为 `ast_inferred`。
- Go 参数类型环境保留 `http.ResponseWriter` 这类限定 receiver 类型。
- Parser 直接生成 `net/http ResponseWriter.Write` 的 resolved ToNode。
- resolver 和 external-call synthesis 保留结构化标准库 receiver 调用，不再降级为 `text_matched`。
- Java/C++ 裸方法调用通过调用源方法 owner 推断隐式 receiver，并沿 `extends` 链解析到父类方法。
- Java import 型 `extends` 目标、C++ `common::VulnChild` qualified base class 均已进入结构化继承解析。

## 4. P1 问题

`confidence_raw=0` 表示生产侧没有显式写入 raw confidence，不等价于低可信。可信度判断以 `origin/tier` 为准：`lsp_resolved`、`ast_resolved` 高于 `ast_inferred`，`text_matched/speculative` 纳入弱来源预算。

后续应按语言和边类型拆分 `ast_inferred`，重点审计 `calls`、`arg_of`、`returns_to`、`value_flow` 中缺少 receiver/type 约束的推断。

## 5. 建议执行顺序

1. P1：按语言和边类型拆分 `ast_inferred`，优先审计 `calls`、`arg_of`、`returns_to`、`value_flow`。
2. P2：扩展 parser/resolver diff 的语义说明，区分可接受推断与真实风险。
3. P2：仅在生产逻辑确有显式打分需求时补 raw confidence；不把 raw=0 作为质量缺陷。

## 6. 已落地的质量门

- `TestIndexer_MultiLanguage_DeltaEdges` 和 `TestIndexer_TestdataGo_DeltaEdges` 已接入 resolved-edge 质量预算。
- 质量门禁止 resolved 边 `From/To` 含 `UNRS::` 或 canonical unresolved target。
- 质量门以 `origin/tier` 为可信度依据，不再把 raw confidence 或展示分值作为质量缺陷判断。
- Go/Java/C++/JS/TypeScript/Rust `text_matched` 预算均为 0，Go `speculative` 预算为 0。

## 7. 自动摘要入口

- `TestIndexer_MultiLanguage_DeltaEdges` 和 `TestIndexer_TestdataGo_DeltaEdges` 生成 `testdata-*-indexer-quality.json`。
- 摘要包含 `origin_score_sources`、`origin_score_buckets`、`origins`、`tiers`、`raw_zero`、`origin_score_zero`、`weak_samples`。
- 后续优化从 `weak_samples` 逐条处理，避免依赖人工 grep。
