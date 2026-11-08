# 完整规则扫描引擎

本包提供可独立调用的规则扫描门面，不依赖 MGSAST。规则库由调用方提供；MGSAST 自带 YAML 仍归其应用管理。

## 调用

```go
config := engine.NewEngineConfig()
config.SourceRoot = sourceRoot
scanner := engine.New(engine.Resources{Session: session}, rules, config)
findings, err := scanner.RunWithContext(ctx)
```

`session` 为组合根创建的共享 `queryserv.Session`；引擎借用它，不打开数据库、不创建或关闭另一个 owner。纯文本规则可以不传 Session。需要增强时，组合根将原生 `enrichment.Coordinator` 注入 `Resources.Enhancement`，发布发生在读取租约释放后，最多重试一次。

## 公开能力

- `Run`、`RunWithContext`、`RunWithDiagnostics`：执行规则并保留独立规则的部分结果和失败。
- `RunByRuleTypes`、`RunByRuleTypesWithContext`、`RunRuleModes`：选择模式及失败后是否继续。
- `BuildPlan`、`ExecutePlan`：冻结文件清单、内容摘要和规则身份后执行，空清单不会重新发现目录。
- `ValidateModes`：在查询前检查配置和资源；构造时深拷贝规则。

`EngineConfig` 统一控制有界图预算、共享文本扫描、去重、路径保留、排序及可选源码摘录。显式非零流预算优先于默认值；规则自身的深度配置仍按规则契约生效。配置文件解析属于 `ruleengine/scanconfig`。

## 证据与失败

返回的 `finding.Finding` 是待验证候选。单端搜索不会声明另一端或漏洞已经证明，CF/TF 查询统一调用 CodeIndex 公共流服务。

`Run` 返回的错误可能与有效部分结果并存。`RuleExecutionError` 保留规则身份，底层 `finding.RuleExecutionError` 保存 NODE/CODE 原始执行、缺口与发现截断。冻结计划报告保存目标状态、失败阶段和原始证据。取消、后端失败及不完整查询不能当作完整空结果。

模型复核、审计会话、最终漏洞裁决和应用报告由调用方负责。SARIF 结构化导出可使用 `ruleengine/sarif`。
