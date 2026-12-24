# 函数调用流投影

`chainfuncsflow` 是纯投影包，只读取调用方提供的查询事实，不访问图数据库、文件、规则或候选记录。

- `Project`：把连续的函数体内数据节点折叠为所属函数；显式调用、返回、自递归和再次进入函数保留为独立出现。
- `Flow.Key(true)`：具体函数调用流＋端点 API，供单次查询去重。
- `Flow.Key(false)`：具体函数调用流，不包含端点 API，供跨查询消费者及显式附近行方案选择；附近行方案另行校验来源、精确 sink 函数和行跨度。
- `ExactKey`：原始有序节点、完整关系出现身份、来源与终点位置、端点 API；不进行相邻节点归一化。
- `Description`：原链路的 `文件:行:函数或字段名 → ...` 展示文本，不作为身份键。

函数身份使用权威的 scoped definition ID 和真实定义位置，不能只传函数名或函数正文哈希。嵌套匿名函数必须提供自己的定义身份。位置为 1-based 行与 UTF-8 字节列；文件路径由调用方提供规范形式。

调用方必须明确标注边为 `local`、`call`、`spawn` 或 `return`，并提供完整的出现级证据身份。未知归属、缺失身份、边与节点不对齐或跨函数的 `local` 关系不能生成函数流身份。没有端点 API 时只能生成忽略端点的函数流键，不能进行查询级函数流去重。

`spawn` 保留异步函数进入语义，与同步 `call` 的函数流身份不同。查询事实层仅将明确的 goroutine `spawns` 边与 `return_usage=goroutine` 的 `calls` 边投影为相同的异步进入；位置、归属或标记缺失及冲突时不猜测。原始图边、EvidenceIdentity 和 ExactKey 不变，归并由显式函数流步骤处理，其他异步模式暂不扩展。

本包不做入口别名判断；权威 Event／Contract 等价入口及入口前缀覆盖由 `chaindedup.RetainEntries` 处理。查询事实由 `tools/queryserv.QueryChainFacts` 在原 Session 快照内读取。跨规则消费者 `ruleengine/resultdedup` 显式使用不含端点 API 的函数流，基础工具不依赖该业务层。Agent 默认查询策略保持原值。
