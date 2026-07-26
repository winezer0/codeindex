# mgsast 后续任务清单

> 规划日期：2026-07-26
>
> 本文件仅记录跨项目后续任务。mgsast 当前由其他开发者维护，在获得协作确认前，不从 codeindex 任务中修改 mgsast 代码。

## 目标边界

mgsast 是审计语义拥有者，负责规则加载、source/sink/sanitizer 匹配、漏洞分类、严重度、finding 与 SARIF。mgsast 可以消费 codeindex 的规则无关图查询；codeindex 不依赖 mgsast。

MCP 仍处于开发阶段，不要求保留 codeindex 旧审计工具的兼容性。未来 mgsast 应注册自己的审计工具，而不是要求 codeindex 恢复内嵌规则。

## 任务表

| 任务 ID | 优先级 | 功能 | 作用 | 依赖 | 代码量 |
|---|---|---|---|---|---|
| MGSAST-P0-001 | P0 | 规则模型盘点与稳定 ID | 建立唯一规则来源和可复现审计版本 | 当前 YAML loader | 中 |
| MGSAST-P0-002 | P0 | codeindex 图查询适配器 | 使用节点和路径证据执行 CF/TF 分析 | codeindex `find_dataflow_paths` | 中 |
| MGSAST-P0-003 | P0 | sanitizer 上下文语义 | 避免“经过 sanitizer 名称即安全”的错误结论 | 规则模型、路径证据 | 大 |
| MGSAST-P1-004 | P1 | mgsast 审计 MCP 工具 | 提供规则列举、污点路径和敏感 API 审计 | 前三个任务 | 大 |
| MGSAST-P1-005 | P1 | finding 与 SARIF 证据增强 | 输出规则版本、图路径和截断状态 | 图查询适配器 | 中 |

## MGSAST-P0-001 规则模型盘点与稳定 ID

- 盘点 `mgsast/rules/**/*.yaml` 中重复、冲突、空 source 和无法命中的规则。
- 保持旧 YAML 兼容读取，增加稳定 rule ID 和 rule version。
- 统一 language、framework、category、severity、mode、source、sink、sanitizer 和最大深度语义。
- 缺少 ID 的旧规则使用确定性 legacy ID，并记录兼容来源。
- 规则模型继续由 mgsast 拥有，不抽到 codeindex。

## MGSAST-P0-002 codeindex 图查询适配器

- 调用 codeindex 的符号搜索、入口点、调用路径和多源到多目标数据流路径。
- mgsast 根据规则匹配 source/sink 节点，再把节点 ID 交给 codeindex 查询路径。
- 适配器传播 Origin、Tier、confidence、扫描量和截断状态。
- 避免直接依赖 codeindex 的具体 SQLite 实现；优先使用稳定 MCP/服务协议。
- 不允许 codeindex 反向导入 mgsast。

## MGSAST-P0-003 sanitizer 上下文语义

- 至少区分 `complete`、`contextual` 和 `unknown`。
- sanitizer 必须绑定漏洞类别和适用上下文，不能只按函数名全局判断。
- finding 保留 sanitizer 规则 ID、版本、路径位置和判断依据。
- sanitizer 命中不得自动转换为“安全”；证据不足时保留 unknown。

## MGSAST-P1-004 mgsast 审计 MCP 工具

未来由 mgsast 注册：

- `list_audit_rules`
- 规则驱动的 `taint_paths`
- 规则驱动的 `audit_sensitive_api`

要求：

- 工具消费 mgsast 唯一规则源。
- 返回规则 ID、版本、漏洞类别、严重度、路径证据和不确定性。
- 敏感 API 名称命中不得被描述为已确认漏洞。
- 不要求兼容 codeindex 开发期旧工具 schema。

## MGSAST-P1-005 finding 与 SARIF 证据增强

- finding 包含 source、sink、sanitizer、调用路径和数据流路径证据。
- SARIF 包含稳定 rule ID、版本、代码位置、路径和截断状态。
- 区分 confirmed、candidate、sanitized、contextual 和 unknown，最终枚举由 mgsast 团队确认。
- 相同输入、规则版本和 codeindex 产物必须生成稳定结果。

## 协作前置条件

开始修改 mgsast 前需与其维护者确认：

1. 规则模型演进和 YAML 兼容策略。
2. codeindex 查询采用 Go API、MCP 还是独立服务协议。
3. mgsast 审计 MCP 的工具名称和输出 schema。
4. sanitizer 状态和 finding 状态的稳定枚举。
5. 跨仓库集成测试和发布顺序。
