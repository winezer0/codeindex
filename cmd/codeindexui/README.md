# CodeIndex 图谱工作台

独立的本地代码图谱及规则工作台，默认监听 `127.0.0.1:28080`。图谱页面与规则管理、规则审计页面来自原 mgsast-web，规则页面及依赖维护在本应用的 `frontend/src/rules` 中，使用本地导入，不作为共享前端包。AI 验证与审计任务继续由 MGSAST 提供。

从 codeindex 目录构建并启动：

可直接执行 `start-codeindexui-build.bat 28080`，它会检查前端依赖、构建页面并启动服务。

与 mgsast 对应的启动脚本位于 codeindex 根目录：

- `start-codeindexui-build.bat [HTTP端口]`：检查依赖，执行前端 lint、测试和构建，再编译并启动内嵌页面的程序；默认端口 28080。
- `start-codeindexui-dev.bat [前端端口] [API端口]`：独立检查依赖、准备 Go 内嵌编译所需的前端资源、编译开发 API，再分别启动 API 和支持热更新的 Vite；不调用构建启动脚本，也不执行 lint 或测试。默认端口分别为 28081、28080。Vite 通过 `CODEINDEXUI_API_PORT` 代理 API，端口占用时直接报错。

两个脚本均可从其他工作目录调用，不需要 `config.yaml`。例如 `start-codeindexui-dev.bat 28081 8082`；开发模式关闭两个服务窗口即可停止。

```powershell
npm.cmd --prefix cmd/codeindexui/frontend ci
npm.cmd --prefix cmd/codeindexui/frontend run build
go run ./cmd/codeindexui -port 28080
```

前端构建必须在 Go 编译前执行，生产资源通过 go:embed 嵌入程序。开发时在另一个终端运行 `npm.cmd --prefix cmd/codeindexui/frontend run dev`；Vite 默认将 `/api` 代理到 28080，可通过 `CODEINDEXUI_API_PORT` 修改。

项目页支持打开现有索引、增量索引、重建、取消任务及语义提供者选项。调用流直接复用 CodeIndex 原生查询与 enrichment，通过节点和源码定位端点；规则 source/sink 发现与规则配置不属于图谱工作台。

定向检查：

```powershell
go test ./projectindex/... ./cmd/codeindexui/...
npm.cmd --prefix cmd/codeindexui/frontend test
npm.cmd --prefix cmd/codeindexui/frontend run lint
```

两个应用独立启动：CodeIndexUI 默认 28080，MGSAST 审计工作台 `cmd/mgsast-webui` 默认 8081。CodeIndexUI 不提供“代码审计”跳转入口；使用审计功能时请单独打开 MGSAST 审计工作台。两边项目目录须指向同一台机器上的相同目录；索引准备与共享查询遵循各自当前入口的配置。

自定义跳转地址需在前端构建前设置环境变量：CodeIndexUI 使用 `VITE_MGSAST_URL`，mgsast 使用 `VITE_CODEINDEXUI_URL`。它们是构建期配置，改端口后需要重建前端。scope/package 用于图谱显示上下文，审计扫描范围由审计页自身配置决定。

审计使用独立只读快照，工作台可以在审计期间刷新索引；重新加载审计项目后才读取最新索引。旧 mgsast 图谱页面和 API 已移除。

## 规则目录与启动参数

CodeIndexUI 暂不支持配置文件，不读取 `config.yaml`，也不接受 `-config`。可通过启动参数指定用户规则目录：

```powershell
codeindexui.exe --port 28080 --rules-dir C:/shared/rules
```

不指定 `--rules-dir` 时，先选择可执行文件旁已存在的 `rules`，再选择启动工作目录下已存在的 `rules`。只使用一个目录，不合并；空目录同样优先。两个目录都不存在时，以可执行文件旁的 `rules` 作为首次保存位置。显式相对路径按启动工作目录解析，显式缺失目录作为空目录，首次保存才创建。普通文件、权限或读取错误直接报错，不悄悄切换目录。启动日志包含选中的绝对路径和来源。

用户规则直接存为 `rules/<语言>/<ID>.yaml`；无语言限制时为 `rules/any/<ID>.yaml`，不增加 `user` 层。内置规则嵌入二进制，不写入该目录。原有规则文件不会被自动移动。

规则管理无需打开项目；规则审计借用当前项目索引，不重新创建查询实例。默认包含 84 条只读内置规则；相同 ID 的用户定义整条覆盖原版，关闭内置规则仍可执行用户定义。管理页支持总开关、单条启停、查看原版、覆盖、新 ID 复制、测试和修订冲突提示。

每次启动默认启用内置规则，用户可在 Web 规则管理页面手动关闭内置总开关或禁用单条规则。启停只更新当前应用的内存状态，对后续扫描生效；重启后恢复默认启用。用户规则内容仍保存到选定目录；修改目录后重启。每次扫描固定规则定义、来源、摘要和计划，历史报告不跟随管理页编辑改变。详见 [统一目录](../../ruleengine/catalog/README.md)。
