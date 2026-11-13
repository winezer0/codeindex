# 内置规则

84 条默认规则从原 `mgsast/rules/user` 按 ID 和原始内容迁入，使用 `go:embed` 随 CodeIndex 发布。运行时无需部署默认 YAML，不允许通过管理接口修改或删除原版。

`List` 返回经通用校验、按 ID 排序的定义和字节摘要；`Load` 提供独立副本及可选语言筛选；`Digest` 标识整个规则包。应用应使用相邻 `catalog` 合并用户规则及启停策略。
