@../AGENTS.common.md

# codeindex 专用规范

1. 节点和边类型必须使用 parser `basetypes` 的预定义常量，禁止硬编码字符串字面量。
2. 所有关联边的目标必须使用 parser `basetypes.ToNode` 结构体存储，禁止直接拼接生成 `To` 字段，必须由 `ToNode` 统一生成。
