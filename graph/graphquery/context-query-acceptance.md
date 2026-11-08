# GraphQuery 上下文查询验收矩阵

本文记录 CodeIndex GraphQuery 与原生 ruleengine 对接后的运行时边界。生产查询必须在一个 context reader lease
内完成；新的业务入口不得绕过该边界。

| 能力                         | 生产实现                                                          | 验收标准                                                                                                                                                        | 状态     |
|----------------------------|---------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------|--------|
| 路径/链路查询                    | `compose.NewEngine` + `engine.Traverse`                        | 强制安装标准投影器，仅使用 `ContextQueryReader`，后端错误和取消可返回                                                                                                               | 已完成    |
| Method dispatch projection | `NewContextMethodDispatchProjector`                           | 一个 `QuerySession` 内只构造一次，不能跨 context reader lease 缓存                                                                                                        | 已完成    |
| GraphView 并发               | `GraphView` 只保存不可变 ContextQueryReader/Projector               | 同一 QueryEngine 可并发查询，无共享错误状态                                                                                                                                | 已完成    |
| SQLite projection 快照       | `ProjectionInputsContext`                                     | 节点与边在同一个只读事务中读取                                                                                                                                             | 已完成    |
| SQLite 批量边查询               | `Get*EdgesByNodeIDsContext`                                   | 每个 chunk 一条 `IN` 查询，缺失节点返回空切片                                                                                                                               | 已完成    |
| Graph session lease        | `ContextGraphSessionSource`                                   | 读端与 QuerySession 绑定同一后端，升级或关闭必须等待 session 结束                                                                                                                | 已完成    |
| Store boundary             | `GraphMutationPort` / `ContextReadPort` / `graph_store.Store` | pure mutation helpers use `GraphMutationPort`; coordinated parser/indexer/resolver flows may use `Store`; GraphQuery/MCP/application may not add sync reads | 第一阶段完成 |
| Production composition     | `tools/queryserv.Session.WithService`                          | Rule and tools borrow the same Session; backend publication waits for its read leases                                                                       | 已完成    |
| 兼容同步入口                     | 旧 Reader、旧 session 和别名构造器                                     | 已删除；GraphQuery 只保留正式 context-aware 构造器                                                                                                                      | 已完成    |
| 工具查询服务                     | `tools/query` 的 Context 方法                                    | 查询入口统一支持取消与错误传播                                                                                                                                             | 已完成    |

## Reader 隔离边界

`ContextQueryReader` 是 GraphQuery 的最小读接口，也是当前唯一的查询读边界。旧的同步 `Reader` 及其兼容构造入口已经删除；新的
GraphQuery、GraphView、QuerySession 不得新增同步读入口。

## 生命周期约束

`tools/queryserv.Session.WithService` 是公共请求级组合入口。组合根创建一个共享 Session，Rule、WebUI 和模型补证借用它；
回调内的 Service 绑定同一 reader lease 和快照，复用 route/method dispatch projection。回调结束后不得保存或复用 Service。
`ruleengine/engine` 不创建或关闭另一个 Session，增强发布必须在所有读取租约释放后进行。

SQLite 的原子快照目前覆盖 GraphQuery 的 method dispatch projection 输入。普通单次查询由 SQLite
的单条语句快照保证；需要跨多次读取保持一致时，必须通过 session/快照能力扩展，不能自行连续调用两个 Reader 方法并假设它们属于同一快照。

CodeIndex 的 PublishSource、Session 与增强发布协调同一后端生命周期；原始读取与 ContextQueryReader 必须绑定在一次租约内。
不得在已有读租约中重新获取 owner 的读取锁，避免升级写锁等待时形成自锁。

Context 接口按实际消费者收敛：节点、边、快照和投影端口保留；无独立消费者的 `ContextNodeQueryReader` 已删除，GraphQuery
继续使用语义明确的 `ContextQueryReader` 作为唯一完整查询边界。

`GraphMutationPort` 已从 `graph_store.Store` 中显式抽出，纯写入辅助函数优先依赖该端口。`graph_store.Store` 的同步读取方法暂时保留给
parser、indexer 和 resolver 的协调读写流程。它们不属于 GraphQuery 的公开读边界；MCP、ruleengine 和应用组合根只使用 context
read ports。待混合读写 mutation pipeline 完成拆分后，再评估从 `Store` 删除同步读取方法。

## 验收命令

```text
go test ./... -count=1
go test -race ./graph/graphquery -count=1
```

测试固定使用根目录规范指定的 `GOCACHE` 和 `GOMODCACHE`，禁止临时切换缓存目录。
