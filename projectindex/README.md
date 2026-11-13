# 项目索引生命周期

复用 CodeIndex 的 indexprep、queryserv 和 enrichment，提供项目加载、增量更新、重建、临时索引校验与发布、进度、诊断及共享查询会话。

- `adapter.NewLocalProjectService`：load/auto/rebuild/ensure/create_missing 生命周期；CodeIndexUI 持有显式索引任务，审计端仅委托 CodeIndex 创建缺失索引。
- `adapter.NewLocalLoader`：工作台查询打开与失败恢复的只读端口；不生成或修复已有索引。
- `adapter.NewLocalPreparer`：底层需要自动准备索引的 CodeIndex 调用方。
- `adapter.NewLocalReader`：严格只读入口；索引缺失或无效时返回错误，不生成或更新索引。
- `adapter.NewLocalAuditPreparer`：mgsast 的审计准备入口；仅缺失时由 CodeIndex 创建，已有索引直接加载，无效时返回错误，禁止隐式更新或重建。
- `domain` 保存诊断，`indexpath` 定义包含测试文件策略的索引文件命名。

审计读者打开独立临时 SQLite 快照，查询根目录仍为源项目目录。整个审计共享一个 Session，关闭时删除快照；不会长期锁住发布中的索引文件，支持 Windows 下图谱工作台重新发布索引。审计中索引保持一致，刷新后需重新加载项目才能读取新版本。

查询后端的 Open 端口接收调用方 context，快照复制响应请求取消或超时，失败后删除部分副本。工作台通过 Loader.Load 打开任务已发布的索引，禁止再次调用 Ensure 触发隐式重建。

`ProjectModeCreateMissing` 复用原生生成、校验、暂存和清理流程，使用同目录硬链接进行原子发布；目标已被其他调用方创建时返回冲突，不覆盖新索引。创建或查询失败时终止本次准备，错误向调用方传播。
