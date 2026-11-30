# ruleengine/rule

规则格式、严格解码、校验、规范化、定义摘要、文件加载及通用目录管理的唯一实现。规则内容与路径由调用方提供；本包不内置 MGSAST 规则库，也不依赖模型、审计任务或报告。

## 使用

调用 `NewLoader(paths...).Load()` 加载并校验 YAML；`LoadTolerant()` 保留逐条错误。`Rule.Validate()` 校验显式 `match`、`confirmation_kind`、`locate`、端点、过滤器和测试用例。`NewFileCatalog(root)` 管理调用者目录中的规则及修订冲突。相邻 `plan` 包生成确定性计划及规则定义摘要。

`match` 为 `direct / call / taint`，`locate` 为 `NODE / CODE`；`confirmation_kind` 引用相邻 `evidencekind` 的中立确认契约。规则匹配只生成候选，最终判断由调用方完成。未知及废弃字段报错；规则说明不能作为源码事实。

`confirmation_kind` 必填，仅接受 `data / call / state / resource / config / secret`。缺失、空字符串及 `auto` 均不推导默认值。旧字段 `verify` 被明确拒绝，并提示改用新名称；新旧字段同时出现也报错。此字段不控制任务验证开关或验证引擎。

默认 YAML 已迁至相邻 `builtin` 并嵌入发布，应用通过 `catalog` 合并用户文件与启停策略。`FileCatalog` 只负责用户规则文件：ID 唯一、同名可共存、严格 YAML、乐观修订与跨进程写入协调。真实规则库的审计验证留在 MGSAST。
