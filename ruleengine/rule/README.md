# ruleengine/rule

规则格式、严格解码、校验、规范化、定义摘要、文件加载及通用目录管理的唯一实现。规则内容与路径由调用方提供；本包不内置 MGSAST 规则库，也不依赖模型、审计任务或报告。

## 使用

调用 `NewLoader(paths...).Load()` 加载并校验 YAML；`LoadTolerant()` 保留逐条错误。`Rule.Validate()` 校验显式 `match`、`verify`、`locate`、端点、过滤器和测试用例。`NewFileCatalog(root)` 管理调用者目录中的规则及修订冲突。相邻 `plan` 包生成确定性计划及规则定义摘要。

`match` 为 `direct / call / taint`，`locate` 为 `NODE / CODE`；`verify` 引用相邻 `evidencekind` 的中立确认契约。规则匹配只生成候选，最终判断由调用方完成。未知及废弃字段报错；规则说明不能作为源码事实。

现有 MGSAST YAML 继续位于 `mgsast/rules/`，对应真实规则库验收留在 MGSAST。通用格式及加载单元测试随实现维护在本包。
