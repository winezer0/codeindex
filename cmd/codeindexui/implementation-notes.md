# CodeIndexUI 实施记录

图谱 UI、HTTP 适配及项目索引工作区由原 mgsast-web 复制迁入，保留原有图谱交互、分页和筛选。CodeIndexUI 现已装配通用规则管理、规则审计及共享规则目录；AI 审计页面仍属于 MGSAST。调用流仅使用原生 CodeIndex 节点与源码定位能力，规则 source/sink 端点已删除。

项目生命周期统一到 CodeIndex 的 projectindex，复用 indexprep、queryserv、enrichment。mgsast 所有原 graphindex/application、domain、indexpath 引用均迁到 CodeIndex，旧通用实现删除；审计应用通过 NewLocalAuditPreparer 自动创建缺失索引并加载私有快照。其 graphindex/adapter 仅保留审计消费者集成测试。

## 2026-11-14 审计缺失索引策略

新增 ProjectModeCreateMissing、Service.CreateMissing 和 adapter.NewLocalAuditPreparer，复用 projectindex 原有生成、暂存、诊断、打开及清理流程。仅缺失时创建；已有索引交由原生打开校验，无效时返回错误，禁止自动更新或重建。严格只读 NewLocalReader 和 CodeIndexUI 的 Load/auto/rebuild 行为保持独立。

审计端口仍打开私有查询快照，不占用发布路径；包含测试文件策略沿 indexpath 选择。创建前要求源码根目录存在，避免错误路径被当作新目录创建。新增 create-only 发布端口使用同目录硬链接，确保并发首次创建或 CodeIndexUI 已完成发布时不被覆盖；竞争失败由调用方重试加载，硬链接不可用时显式失败。无新增业务包，审计适配器留在 projectindex/adapter，依赖方向保持 mgsast → CodeIndex。

针对性正常模式测试及 vet 通过；projectindex 覆盖率 91.1%、adapter 80.6%、domain 100%、indexpath 80%。新策略测试的 JSON 计时为 1.37 秒（race 模式），HTTP 交接为 1.68 秒；作为确定性准入/发布正确性门禁不在短模式跳过。未执行 workspace 全量测试，未调用真实 AI Provider。

mgsast 审计连接读取临时私有 SQLite 快照，并在整个审计共享单个 Session。快照避免 Windows 下长期占用发布文件，保证审计内一致性；刷新索引后需重新加载审计连接。临时目录由 Session 关闭负责删除。工作台写入仍由唯一 projectindex 生命周期控制。

两个 Web 应用以 URL 传递 project、scope、package、include_test_files，地址分别由 VITE_MGSAST_URL/VITE_CODEINDEXUI_URL 在构建时指定。审计保留上下文供返回图谱使用，不把图谱显示过滤器隐式应用到审计扫描。mgsast 保留审计结果所需 symbol/source 证据端点，但不再公开图谱查询或索引任务 API，旧路径返回 404。

失败或取消的索引任务在脱离原连接后尝试恢复查询所有者，恢复失败合并到原错误。关闭顺序为 HTTP 等待在途请求，然后 workspace 取消任务并释放 Session。默认仅监听 localhost:28080。

定向测试涵盖原生索引到 HTTP 图查询、多语言调用流、取消/发布/失败恢复、跨应用索引发布与真实规则扫描，以及前端导航/深链接。架构测试阻止 CodeIndex（包括测试代码）导入 mgsast。未执行整个 workspace 全量测试；各包覆盖率及最终验证结果见根 TODO 进度。

最终定向回归通过：迁移业务包合并覆盖率 83.2%，生命周期/adapter/项目 API/图谱/调用流/HTTP/展示/工作区各业务包均超过 80%；前端 168 项测试、lint、构建通过。mgsast 前端 129 项测试、lint、构建通过，新增连接/证据边界及跨应用规则审计回归通过。服务启动和首页 HTTP 检查通过，浏览器连接不可用，目视验收仍在 TODO 中保留。

## 2026-11-13 边界修复

工作区 GraphIndexes 改为 projectindex.Loader，只暴露 Load；组合根及测试装配使用 NewLocalLoader。任务已完成 load/auto/rebuild 决策后，查询打开和失败恢复不再经过 Ensure。加载缺失或损坏索引返回错误，保留原索引字节及已有活动连接，不隐式启动生成或绕过任务发布钩子。

projectindex.Dependencies.Open 接收 context 并沿本地打开、审计快照复制传递。回归验证开始前取消、复制首块数据后取消、临时目录不可用及错误后的清理；原始发布文件保持不变。新增完整工作台装配测试保留在短模式，作为确定性的生命周期正确性门禁；JSON 计时为 0.25 秒，取消回归为 0.02 秒。

本轮相关包正常模式测试、真实 HTTP/多语言及跨消费者回归、定向 race 和相关 vet 通过。本轮跨包合并覆盖率：projectindex 94.1%、adapter 80.3%、workspace 84.9%、projecthttp 83.0%、domain/indexpath 100%。未运行整个 workspace 全量测试。该轮浏览器和原生桌面通道均不可用，目视验收当时保留待办。

## 2026-11-13 最终验收与持续门禁

使用本机 Chrome 实际渲染检查项目管理、关系图谱、节点源码、规则结果及详情；使用 vulndemo/easy/go 完成自动构建、图谱菜单查询、跳转 mgsast 规则扫描、增量更新和审计重新加载。图谱包含 6 个文件、48 个节点、102 条边。AI 配置、Provider 和 Session 页面仅做只读检查，没有调用真实 AI Provider。

修复新浏览器没有最近项目记录时，已连接服务的项目选择器显示空白的问题。当前项目使用服务端连接状态，缺失的本地选项临时补齐，不自动写入最近项目；新增 App 导航回归，lint、类型检查和构建通过。

根 script/test-workbench-boundaries.ps1 汇总双前端和生命周期/HTTP/架构测试及 vet；GitHub Actions 使用 Windows X64 自托管运行器执行同一入口。workspace 测试脚本先构建两个前端，避免干净检出时缺少嵌入资源。门禁默认不执行付费 Provider 测试，不代表整个 workspace 全量测试；远端 CI 未触发。

## 2026-11-17 规则工作台

- 规则页面最初从 MGSAST 实际代码提取。按最新要求全部归入 `frontend/src/rules`，仅通过本地相对路径导入；移除共享 npm 包、外部文件依赖、Vite 跨目录访问及符号链接专用配置。规则页面、编辑器、证据与国际化仍在同一功能目录，保留原有交互。
- 原 MGSAST 规则编辑、管理、序列化、结果和诊断测试随实现迁入本应用。按已有居中诊断弹窗契约同步旧断言，仍验证预算、证据缺口、局部失败、焦点恢复和可用结果；不恢复旧抽屉布局。MGSAST 规则管理页面暂时移除，后续独立实现前端；后端规则目录及 HTTP 能力继续共享。
- 本轮针对性前端测试 113 项、lint、类型检查及生产构建通过，Go `TestWorkbenchRoutes` 通过。逐文件核对迁移的 40 个实现文件，无缺失；除规则国际化改用本应用的语言存储键外，源码内容保持一致。两个应用清单与锁文件均无共享前端包或跨目录文件依赖，专项脚本语法检查通过。
- 不支持配置文件，移除 `-config` 与自动读取 `config.yaml`；`--rules-dir` 指定用户目录。按最新要求移除 `--builtin-rules`，内置规则启动时默认启用，由 Web 规则管理页手动禁用；仅在内存中生效，重启恢复默认。目录发现统一调用 `ruleengine/catalog.ResolveUserDirectory`：显式路径、可执行文件旁已存在的 `rules`、启动工作目录下已存在的 `rules`，都不存在时保留前者供首次保存。空目录也优先，不合并、不添加 `user` 层，异常不静默回退；记录绝对路径和来源，不移动已有文件。
- 管理 HTTP 复用 `ruleengine/rulehttp`，扫描借用当前 workspace 的 PreparedIndex，执行前冻结计划，保留来源、完整性诊断和原生证据。`run` 负责启动参数和信号，`serveWorkbench` 接收上下文并统一关闭 HTTP、规则测试及项目资源；取消与监听失败均有定向回归。
- 资源关闭先停止并等待批量规则测试，再释放项目资源。选择使用 ID；未选择参数和显式空数组具有不同语义。

## 2026-11-17 服务端路径浏览器

- 新增公开的 `filebrowser` 能力包，只负责列出目录、文件元数据及起始位置；调用方通过 `Options.AllowedFileNames` 限制可见文件。CodeIndex 项目 HTTP 适配器负责数据库白名单和项目根目录语义。
- Windows 根位置由系统驱动器列表生成，Unix 根位置从 `/` 开始；浏览不调用 PowerShell、shell 命令或图形桌面接口。
- 浏览 API 只返回路径与条目元数据。当前 CodeIndexUI 仅绑定 localhost；未来由 MGSAST 使用时可直接导入 Go 包，并复用/复制前端浏览组件后接入自身 API。
- 验证通过：`go test ./filebrowser ./cmd/codeindexui/internal/projecthttp ./cmd/codeindexui`、前端 35 项定向测试、TypeScript/Vite 构建、相关文件 ESLint，以及 `filebrowser` 的 Linux 交叉编译。整个 `projecthttp` 包从 Windows 交叉编译时被现有 tree-sitter Dart/Swift Go 绑定的 build constraints 阻断；未执行 workspace 全量测试。
