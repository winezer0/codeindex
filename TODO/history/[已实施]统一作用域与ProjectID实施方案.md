# 统一作用域与 ProjectID 实施方案

## 1. 文档目的

本文统一 `codeindex` 的 Workspace、Repository、Project、Package、File 五类概念，明确 `ProjectID` 的生成规则，并规划
ParserContext、节点 ID、物理路径、存储隔离和查询筛选的后续实现。

本方案保留 `RepoPrefix` 字段，但最终值自动组合为“逻辑名称|workspace 相对规范化 realpath”；该路径只参与仓库身份，不拼接到
`FilePath`。

## 2. 当前问题

当前实现已经具备作用域模型的主体，但概念和接口还没有完全统一：

- `WorkspaceID`、`RepoPrefix`、`ProjectID` 分散在 `Node`、`ToNode`、Meta、ImportBinding 和存储接口中。
- `ProjectID` 已经主要使用项目根目录的仓库相对路径，但缺少正式的生成规范和稳定性约束。
- `ModuleName`、`ProjectID`、`PkgName` 都可能被理解成“项目名”，容易被错误合并。
- `RepoPrefix` 在语义上是仓库身份，但历史命名容易让调用方误认为它是文件路径前缀。
- 查询层已有 `RepoPrefix`、`Package`、`Language` 筛选，但缺少统一的 `WorkspaceID`、`ProjectID` 作用域筛选。
- ParserContext 的能力没有形成明确的支持矩阵，筛选能力和 parser 实际支持能力容易错配。
- 多仓库同名概率较低；最终 `RepoPrefix` 通过 workspace 相对规范化 realpath 自动区分同名仓库。

当前实现中的重要基线：

- `precontext/projectindex` 按项目根目录相对仓库根目录生成 `Project.ID`，仓库根项目为 `.`。
- `precontext/moduleindex` 为 Project 补充 manifest、模块名、语言和依赖。
- `precontext/parserctx.Build` 将 ProjectID 放入 `WorkspaceContext`，将 ModuleName 放入 `ModuleContext`。
- `indexer/prefixer.go` 将文件归一化为仓库相对路径；`RepoPrefix` 的 realpath 部分只用于身份，不重新拼接到 `FilePath`。
- 节点 ID 已将 `PkgName`、`RepoPrefix`、`WorkspaceID`、`ProjectID` 等字段编码进统一 ToNode ID。

## 3. 目标模型

### 3.1 展示层级

默认展示层级采用：

```text
Workspace
└── Project
    └── Package
        └── File
            └── Symbol
```

`Repository` 默认作为补充信息隐藏；当 Workspace 包含多个仓库，或发生同名冲突时再显示。

### 3.2 内部作用域

内部身份使用以下复合范围：

```text
(WorkspaceID, RepoPrefix, ProjectID, PkgName, FilePath, SymbolPosition)
```

其中 `RepoPrefix` 是 Workspace 内的规范仓库身份，格式为 `escapedLogicalName|escapedWorkspaceRelativeRealpath`，必须唯一且不作为
`FilePath` 层级。

推荐在 codeindex 内部逐步引入以下概念结构：

```go
type CodeScope struct {
	WorkspaceID string
RepoPrefix  string
	ProjectID   string
	ScopeID     string
}

type CodeLocation struct {
	Scope    CodeScope
	PkgName  string
	FilePath string
}
```

本次采用一次性重构：Node、ToNode、Meta、存储列和公共请求合同同步切换到新结构，不保留旧字段兼容层。

`RepoPrefix` 直接作为规范仓库身份参与 Scope 计算。其路径部分经过 realpath 归一化；仓库移动后产生新身份。为避免 Node ID
膨胀，节点身份不重复编码完整 Scope，而使用短 `ScopeID`：

```text
RepoPrefix   = escapedLogicalName|escapedWorkspaceRelativeRealpath
ScopeID      = "s_" + Base32-96(lengthPrefixed(WorkspaceID, RepoPrefix, ProjectID))
NodeID       = identityVersion + ScopeID + local node identity
```

`ScopeID` 只用于内部主键、边和 sidecar；AI、WebUI、CLI 和日志默认展示 `WorkspaceID / RepoPrefix / ProjectID`。API 同时返回短
ID 和完整可读 Scope，调用方不得自行反算或重复生成映射。

### 3.3 字段职责

| 字段            | 语义                                  | 来源                                      | 是否进入物理路径          |
|---------------|-------------------------------------|-----------------------------------------|-------------------|
| `WorkspaceID` | 组织、产品或索引工作区边界                       | 上层配置或工作区根目录                             | 否                 |
| `RepoPrefix`  | Workspace 内名称与相对 realpath 组成的规范仓库身份 | 显式配置或仓库探测 + workspace 相对 realpath       | 否（不作为 `FilePath`） |
| `ScopeID`     | 完整 Project Scope 的短内部身份             | WorkspaceID、RepoPrefix、ProjectID 的版本化摘要 | 否                 |
| `ProjectID`   | 仓库内项目边界的确定性路径 ID                    | 项目根目录相对路径                               | 否                 |
| `ModuleName`  | 某生态 manifest 中声明的逻辑模块名              | `go.mod`、`package.json` 等               | 否                 |
| `PkgName`     | 当前节点所属的语言级包名                        | 源码声明、PackageIndex、解析器                   | 否                 |
| `FilePath`    | 仓库内相对文件路径                           | 文件扫描和 parser                            | 是，但仅作为相对路径        |

## 4. ProjectID 生成规则

### 4.1 核心定义

```text
ProjectID = normalize(relative(projectRoot, repoRoot))
```

规则如下：

1. `projectRoot` 是当前文件所属的最深项目根目录。
2. `repoRoot` 是当前 `RepoContext.RootPath`。
3. 使用仓库相对路径，不使用绝对路径。
4. 统一使用 `/` 分隔符。
5. 仓库根项目固定使用 `.`。
6. 禁止出现空值、绝对路径和 `..` 路径段。
7. `ProjectID` 不使用 manifest 中的 name/module 字段直接生成。
8. `ProjectID` 只保证同一仓库相对路径下可重复计算；项目目录移动或重命名等价于删除旧 Project 并创建新 Project。

示例：

```text
repo/go.mod                         → "."
repo/services/api/go.mod            → "services/api"
repo/packages/web/package.json      → "packages/web"
repo/tools/worker/pyproject.toml    → "tools/worker"
```

### 4.2 项目根目录发现

按当前文件路径向上查找项目标记，选择距离当前文件最近的项目根目录。项目索引必须按最长路径优先匹配。

仓库始终具有隐式根 Project `.`，即使根目录没有 manifest；不属于任何嵌套 Project 的文件归属该根 Project。权威项目标记包括：

```text
go.mod
package.json
Cargo.toml
pyproject.toml
setup.py
pom.xml
build.gradle
build.gradle.kts
composer.json
Gemfile
mix.exs
```

以下文件不能单独创建项目边界：

```text
go.sum
package-lock.json
yarn.lock
pnpm-lock.yaml
Cargo.lock
Directory.Build.props
Directory.Build.targets
```

锁文件和公共构建配置只能作为已有项目的补充信息，不能单独创建 Project 或 Module。扫描还必须遵守统一忽略目录和显式排除配置；被排除目录中的
manifest 不创建项目边界。

### 4.3 多 manifest 项目

同一个目录可能同时包含多个生态的 manifest。采用“每种生态各自权威”规则：

- `ProjectID` 仍然只由目录相对路径决定；
- `ModuleName` 和依赖信息按生态系统分别保存；文件语言属于 ParserContext，不属于 ProjectModule；
- 不允许因为 manifest 名称不同而创建多个 ProjectID；
- 跨生态 manifest 同时保留，不构成冲突；
- 同一 `(ProjectID, Ecosystem)` 最多存在一个权威 Module；
- 同生态出现多个候选 manifest 时，保留 `os.ReadDir` 文件名字典序遇到的第一个，忽略后续候选，不合并名称或依赖；
- manifest 选择不作为稳定身份的一部分，也不影响 `ProjectID`；
- Python 的 `pyproject.toml` 和 `setup.py` 可创建 Module；`requirements.txt` 只补充已存在 Python Module 的依赖；
- 结构化 manifest 语法无效或 manifest 无法读取时，本次 ModuleIndex 扫描失败，但不改变 ProjectIndex 中的 `ProjectID`。

将当前单一 `moduleindex.Module` 扩展为：

```go
type ProjectModule struct {
	ProjectID  string
	Ecosystem  string
	Name       string
	Root       string
	ManifestPath string
	Dependencies []manifest.Spec
}
```

`ModuleIndex` 使用 `ProjectID -> map[Ecosystem]ProjectModule` 保存数据。ParserContext 根据当前文件语言选择对应生态
Module，并始终以当前文件语言填充 ModuleContext.Language。存在 ModuleIndex 但没有匹配生态时，ModuleName 和 Dependencies
必须为空，禁止回退到其他生态或全局聚合结果。

### 4.4 ProjectID 与 ModuleName 的边界

错误方案：

```text
ProjectID = go.mod 中的 module 名称
ProjectID = package.json 中的 name
```

原因：

- 模块名可能被修改，导致整个图身份变化；
- 不同仓库可以使用相同模块名；
- 同一仓库内可能出现多个同名 package.json；
- 模块名是语言生态语义，不是物理项目边界。

正确方案：

```text
ProjectID  = services/api
ModuleName = example.com/services/api
PkgName    = api
```

## 5. RepoPrefix 处理规则

### 5.1 作为规范仓库身份

`RepoPrefix` 不进入：

- `FilePath`；
- `SourceFile`；
- 项目相对路径；
- PackageIndex 的物理目录值。

`RepoPrefix` 同时用于展示、查询和结果补充，并承担 Workspace 内唯一仓库身份。以下仓库级行为统一使用
`(WorkspaceID, RepoPrefix)`：

- 节点和 ToNode 身份；
- repo 级删除、快照、增量索引；
- import binding、ref fact、coverage 等 sidecar 隔离；
- resolver 的跨仓库边界判断；
- 查询筛选；结果仍同时返回 RepoPrefix。

### 5.2 重名保护

`RepoPrefix` 是必须字段，生成规则为：

```text
RepoPrefix = 显式仓库前缀或仓库探测得到的规范前缀
```

同一 Workspace 内 `RepoPrefix` 必须唯一；重复时拒绝索引，禁止静默覆盖。

RepoPrefix 是公开且规范的仓库身份，格式为 `名称|workspace 相对规范化 realpath`；它不写入 `FilePath`，但必须参与 ScopeID
计算。仓库移动后必须重新索引。

不提供旧仓库身份字段的兼容读取；旧数据库必须重建。

### 5.3 完整身份

Project 的完整身份为：

```text
(WorkspaceID, RepoPrefix, ProjectID)
```

禁止把 `ProjectID` 或 `(WorkspaceID, ProjectID)` 当作全局唯一键；多仓库中 `.`、`packages/a` 等 ProjectID 可以重复。

## 6. ParserContext 能力分类

ParserContext 不应被视为单一的“类型筛选维度”，应按能力分类：

| 能力           | 主要字段/对象                                            | 支持范围                                               | 查询含义                              |
|--------------|----------------------------------------------------|----------------------------------------------------|-----------------------------------|
| Scope 注入     | WorkspaceID、RepoPrefix、ProjectID                   | 所有接入 ParserContext 的 extractor                     | 节点身份和隔离                           |
| Project 发现   | ProjectIndex                                       | 所有存在项目标记的语言                                        | 项目边界                              |
| Module 发现    | ModuleIndex、ModuleContext                          | Go、JS/TS、Rust、Python、Java/Kotlin、PHP、Ruby、Elixir 等 | 生态模块名和依赖；语言取当前文件                  |
| Package 识别   | PkgName、PackageIndex                               | Go、Java、Python、Rust、Kotlin、PHP、C/C++、C#、JS/TS 等    | 节点包归属                             |
| Import 分类    | Dependencies、WorkspacePkgs、PathAliases、ImportNames | 已接入 import context 的语言                             | local、dependency、standard、unknown |
| Workspace 成员 | workspace manifest                                 | npm/yarn、pnpm、Cargo                                | workspace package membership      |

必须区分：

- Scope 是索引身份能力；
- Module 是预扫描元数据能力；
- Package 是源码/索引结果，不等于 Module；
- Import source 是边能力，不应作为普通 Node 字段筛选；
- Workspace membership 是关系能力，不等于 `WorkspaceID`。

## 7. ParserContext 数据职责调整

### 7.1 保持现有外部结构

短期保持：

```go
type ParserContext struct {
	Workspace *WorkspaceContext
	Module    *ModuleContext
}
```

避免一次性修改所有语言 extractor。

### 7.2 统一构造入口

所有生产路径必须经过：

```text
ProjectIndex → ModuleIndex（按 Ecosystem）→ parserctx.Build → ParserContext
```

禁止语言 extractor 自己重新扫描 `go.mod`、`package.json` 并覆盖 `ProjectID`。

### 7.3 ParserContext 不承担的职责

ParserContext 不应：

- 保存跨文件解析结果；
- 决定最终 resolver 关系；
- 代替 Node 的 `PkgName`；
- 将 RepoPrefix 拼接到 FilePath；
- 将所有 manifest 名称强行合并成一个 ModuleName。

## 8. 节点 ID、路径和边约束

### 8.1 节点 ID

继续使用统一 ToNode ID，至少保证以下字段参与身份：

```text
Kind
Name
FilePath
StartLine
StartCol
PkgName
WorkspaceID
RepoPrefix
ProjectID
```

ID 使用带版本的长度前缀编码，禁止直接用未转义分隔符拼接。字段顺序固定为空间字段、位置字段、语义字段；空字符串与字段缺失采用同一规范值。行列统一使用
1-based，未知位置使用 `0`。文件外部节点和合成节点必须使用各自稳定的 kind-specific identity，不能伪造文件位置。ID
算法变更必须提升版本并执行全量重建。

`Language`、`TypeName`、`ArgCount` 等现有语义字段继续按当前 ToNode 规则处理，并纳入上述版本化编码合同。`RepoPrefix` 是包含相对
realpath 的规范仓库身份，参与 ScopeID 计算，不作为兼容字段保留。

### 8.2 文件路径

所有写入图和 sidecar 的路径必须满足：

```text
相对于 RepoContext.RootPath
使用 /
不包含 RepoPrefix
不包含绝对路径
不包含 ..
```

需要统一检查 Node.FilePath、Edge.SourceFile、ConstValue.FilePath、ImportBinding.FilePath 和 ref fact 文件路径。

统一规范化顺序：

1. 将 repo root 和输入路径转为绝对 clean path，并解析 symlink/junction 后再判断归属。
2. Windows 盘符和 UNC 主机名采用平台一致的大小写比较；不得仅通过字符串前缀判断路径归属。
3. 使用 `filepath.Rel` 计算相对路径，拒绝绝对结果、`..` 本身及以 `../` 开头的结果。
4. 转为 `/` 分隔符，折叠 `.` 和重复分隔符，执行统一 Unicode normalization。
5. 除仓库根 ProjectID 使用 `.` 外，存储路径不得为空、以 `/` 开头或以 `/` 结尾。

大小写敏感性跟随 canonical repo 所在文件系统；同一次索引中必须固定，不能由调用方输入形式改变。

### 8.3 未解析目标

统一规则：

```text
本地未解析目标       → 继承 caller 的 Scope
明确跨仓库目标       → 使用目标 WorkspaceID、RepoPrefix 和 ProjectID
外部依赖目标         → 不伪造本地 ProjectID
```

Parser、Indexer、Resolver、GraphQuery 必须使用同一规则，不能由各阶段自行补字段。

## 9. 查询和筛选方案

### 9.1 统一 ScopeFilter

新增内部或公共请求结构：

```go
type ScopeFilter struct {
	WorkspaceID string
        RepoPrefix  string
	ProjectID   string
	Package     string
	Language    string
}
```

规则：

1. 请求 DTO 中省略字段表示不限制；存储身份中的空值表示 unknown，二者不得共用同一语义。内部实现应使用指针、可选类型或显式
   presence bit 区分。
2. 非空字段全部使用 AND。
3. `WorkspaceID`、`RepoPrefix`、`ProjectID` 默认精确匹配。
4. `Package` 默认精确匹配；模糊搜索单独提供 `PackageQuery`。
5. 结果必须返回完整 Scope，不能只返回 RepoPrefix。

### 9.2 NodeQuery 扩展

将以下字段补充到 `graph_store.NodeQuery`：

```go
WorkspaceIDs []string
ProjectIDs   []string
Packages     []string
RepoPrefixes []string
Languages    []string
Kinds        []string
```

Memory 和 SQLite 必须保持完全一致的匹配语义、排序语义和空值语义。

Project 筛选必须绑定完整 Scope；只提供 `ProjectIDs` 表示跨所有已选仓库匹配同名 ProjectID，不能解释为全局唯一项目。涉及单个项目的删除、更新和精确读取
API 必须接收完整 `CodeScope`。

### 9.3 Module 和 Parser 能力筛选

`ModuleName`、`ModuleRoot`、`ModuleLanguage` 当前主要保存在 Meta 中，不应直接假设可以高效筛选。可选方案：

1. 第一阶段只支持 Scope、Package、Language、Kind 筛选；
2. 第二阶段将常用 Module 字段提升为独立列；
3. 不支持的筛选字段必须返回 capability error，不能静默返回错误结果。

ParserContext 能力矩阵用于描述数据覆盖范围，不直接作为 NodeQuery 的 `context_type` 字符串筛选。

### 9.4 Import source 筛选

`local`、`dependency`、`standard`、`unknown` 属于 Import Edge 属性，应通过边筛选或关系查询实现，不应混入 Package 筛选。

## 10. 存储设计

### 10.1 主键策略

继续使用 `nodes.id` 作为节点主键，但节点 ID 只编码短 `ScopeID`，不重复拼接 WorkspaceID、RepoPrefix 和 ProjectID。SQLite
增加统一作用域注册表：

```sql
CREATE TABLE code_scopes (
    scope_id         TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL,
    repo_prefix      TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    identity_version INTEGER NOT NULL,
    UNIQUE (workspace_id, repo_prefix, project_id)
);
```

规则：

- `code_scopes` 是 ScopeID 与可读作用域映射的唯一事实来源；
- 相同 ScopeID 对应不同三元组，或相同三元组对应不同 ScopeID 时拒绝写入；
- RepoPrefix 是规范身份的一部分，变更会产生新的 ScopeID，旧 Scope 必须在重建快照中删除；
- Project 移动创建新 ScopeID，并在同一仓库快照事务中删除旧 Scope；
- 不在注册表中保存 canonical 绝对路径；
- Node、Edge 和 sidecar 写入前必须先注册 Scope；
- SQLite schema/identity version 改变后拒绝旧数据库并要求全量重建，不实现迁移。

### 10.2 Memory ScopeRegistry

Memory Store 必须与 SQLite 提供完全相同的 ScopeRegistry 合同：

```go
type ScopeRegistry interface {
	RegisterScopeContext(context.Context, CodeScope) error
	GetScopeContext(context.Context, string) (CodeScope, bool, error)
	ListScopesContext(context.Context, ScopeFilter) ([]CodeScope, error)
}
```

Memory 实现至少维护：

```go
byID    map[string]CodeScope
byTuple map[scopeTuple]string
```

注册、节点批量写入和仓库删除必须位于同一锁或原子批次内。Scope 查询先解析为 ScopeID 集合，再筛选节点；删除
`(WorkspaceID, RepoPrefix)` 时同步清理 Scope、节点和 sidecar。Memory 与 SQLite 共用注册幂等、冲突、Project 枚举、过滤、删除、未知
ScopeID 写入及排序契约测试。

### 10.3 索引策略

在查询需求稳定后，根据实际 benchmark 增加组合索引，候选索引为：

```sql
(workspace_id, repo_prefix, project_id, language)
(workspace_id, repo_prefix, project_id, pkg_name)
(workspace_id, repo_prefix, file_path)
```

不应为了所有字段组合建立大量索引。SQLite 和 Memory 的行为必须先由同一组契约测试固定。

### 10.4 Sidecar 约束

file_mtimes、import_bindings、ref_facts、constant_values、coverage、churn、blame 等 sidecar 必须声明完整主键，至少遵循：

- repo 文件级：`(WorkspaceID, RepoPrefix, FilePath, sidecar-specific key)`；
- project 文件级：`(WorkspaceID, RepoPrefix, ProjectID, FilePath, sidecar-specific key)`；
- node 级：节点 ID 加 sidecar-specific key；
- workspace 级：显式使用 WorkspaceID，不得用 ProjectID 代替；
- RepoPrefix 是新数据的规范隔离键，必须与 WorkspaceID 一起使用。

`ImportBinding` 必须补充 WorkspaceID 和 RepoPrefix。删除、替换、upsert、查询接口必须使用同一完整主键，禁止不同 Workspace
或仓库因相同 RepoPrefix/FilePath 相互覆盖。

### 10.5 失败、重建和原子性

- manifest 内容无法解析、无法读取或项目边界扫描不完整时本次仓库索引失败；ProjectID 算法和已发现边界不因此改变。
- ProjectIndex、ModuleIndex、节点、边和 sidecar 必须作为同一仓库快照原子发布；失败时继续保留上一完整快照。
- Project 目录移动按“删除旧 Scope + 创建新 Scope”处理，二者在同一提交中完成。
- RepoPrefix、ProjectID、路径规范化或 Node ID 算法改变时必须执行全量重建，不读取或混写旧算法数据。
- 数据库保存 schema/identity version；当前版本不匹配时明确拒绝打开。项目处于开发阶段，不实现旧版本迁移和兼容读取。
- 并发查询只能看到更新前或更新后的完整快照，不能看到半写入 Scope。

## 11. 实施阶段

### 11.1 当前实现基线

| 能力                           | 当前状态                                             | 本方案动作                                           |
|------------------------------|--------------------------------------------------|-------------------------------------------------|
| ProjectIndex 与最长根匹配          | 已部分实现                                            | 保留并补齐标记、排除、诊断和路径校验                              |
| 单一 ModuleIndex               | 已实现                                              | 替换为按 Ecosystem 保存多个 ProjectModule               |
| parserctx.Build              | 已部分接入                                            | 保留并统一所有生产入口及生态选择                                |
| NodeQuery                    | 已有 Kind、Language、Package、RepoPrefix              | 保持 WorkspaceID、RepoPrefix、ProjectID 完整筛选        |
| ProjectScope                 | 已存在                                              | 保持 WorkspaceID、RepoPrefix、ProjectID 完整 Scope 语义 |
| Memory/SQLite 查询             | 已部分实现                                            | 使用同一契约测试固定行为                                    |
| RepoPrefix 与完整 sidecar scope | 已实现                                              | 按统一 Scope 合同维护并全量重建旧数据                          |
| WebUI Project Scope          | 已使用 WorkspaceID、RepoPrefix、ProjectID 和 scope_key | 改为后端 ScopeID 精确筛选，继续展示可读 Scope                  |

以下 Phase 表示对现有能力的保留、扩展或替换，不表示全部从零新增。

### Phase 0：规范和不变量

- 固化字段语义和 ProjectID 算法。
- 固化 RepoPrefix、路径 canonicalization、Node ID 编码版本和 sidecar 主键。
- 增加 Scope、路径和 ToNode 的纯函数校验。
- 清理“RepoPrefix 是物理路径前缀”的旧注释和测试数据；保留 `名称|相对 realpath` 的身份说明。
- 不修改数据库结构。

验收：同一文件重复扫描产生相同 ProjectID、FilePath 和 Node ID。

### Phase 1：ProjectIndex / ModuleIndex 权威化

- 明确权威项目标记和锁文件规则。
- 固化隐式根 Project 和统一排除规则。
- 保持最长项目根匹配。
- `ProjectID` 只使用相对根路径。
- ModuleIndex 使用 `ProjectID -> map[Ecosystem]ProjectModule`；同生态保留文件名字典序遇到的第一个 manifest，并支持按
  Project 枚举全部生态 Module。
- 增加嵌套 Go、嵌套 Node、混合 manifest 测试。

验收：模块重命名不改变 ProjectID；移动项目目录只改变预期范围。

### Phase 2：ParserContext 统一构造

- 所有生产解析路径复用 `parserctx.Build`。
- ParserContext 只接受上层 scope 和 ModuleIndex 结果。
- 禁止 extractor 覆盖已有 Workspace、Project、Repo 字段。
- 补充语言能力矩阵和覆盖率报告。

验收：各语言 extractor 得到一致 Scope；import context 只在声明支持的语言生效。

### Phase 3：Scope 和 ID 统一

- 使用包含 RepoPrefix 的 `CodeScope` 内部结构。
- 使用版本化 ScopeID 生成器和统一 ScopeRegistry；禁止各后端、WebUI 或工具层重复计算。
- 统一 Node、ToNode、Edge、Meta、ImportBinding 的 scope 传播。
- 统一本地、跨仓库、外部目标规则。
- 增加 RepoPrefix 在 Workspace 内的唯一性校验。

验收：同名仓库、同名项目、同名包不会覆盖；外部目标不会被误归入本地项目。

### Phase 4：查询合同扩展

- 在现有 NodeQuery 基础上保持 WorkspaceID、RepoPrefix、ProjectID 筛选。
- 扩展搜索和分析请求的 ScopeFilter。
- Memory/SQLite 使用同一契约测试。
- 输出 ProjectScope 和完整节点 Scope。

验收：相同请求在 Memory 和 SQLite 返回相同节点集合及排序。

### Phase 5：存储和性能

- 按查询 benchmark 决定组合索引。
- 为 sidecar 补齐 WorkspaceID、RepoPrefix 及 project/file 级完整主键。
- 验证大仓库和多仓库查询的内存、SQLite 计划和分页性能。

验收：常用 Scope 查询不退化为全表扫描；增量删除不影响其他 repo/project。

### Phase 6：展示层和文档清理

- 默认隐藏 RepoPrefix。
- Workspace 内出现多仓库或冲突时展示 RepoPrefix。
- MCP、CLI、AI 和 WebUI API 返回 ScopeID 及完整可读 Scope（WorkspaceID、RepoPrefix、ProjectID）。
- WebUI 的项目选择值使用后端返回的 ScopeID，筛选请求优先发送 ScopeID；选项文本继续显示
  `WorkspaceID / RepoPrefix / ProjectID`，默认不展示短 ID。
- WebUI 在 ScopeID 不存在或 identity version 变化时清除已保存选择并回退到“全部项目”，禁止复用过期 scope_key。
- 更新 MCP schema、CLI 帮助、README 和设计文档。
- 清理旧的 repo-prefixed FilePath 假设。

## 12. 测试矩阵

必须覆盖以下场景：

| 场景                                  | 断言                                                       |
|-------------------------------------|----------------------------------------------------------|
| 单仓库根项目                              | `ProjectID == "."`                                       |
| 嵌套 Go 项目                            | 最近 `go.mod` 决定 ProjectID                                 |
| 嵌套 Node 项目                          | 最近 `package.json` 决定 ProjectID                           |
| 同名 ModuleName                       | ProjectID 仍由相对路径区分                                       |
| 同名 PkgName                          | 不同 Project/Repo 节点不覆盖                                    |
| 多仓库相同 FilePath                      | 节点 ID 和查询结果隔离                                            |
| 隐式根 Project                         | 根目录无 manifest 时仍存在 `.`，未命中嵌套项目的文件归属 `.`                  |
| npm workspace 三层项目                  | 根 package.json 和两个成员分别生成 `.`, `packages/a`, `packages/b` |
| RepoPrefix 冲突                       | 同一 Workspace 重复时拒绝索引                                     |
| 跨生态 manifest                        | ProjectID 不分裂，每个生态分别保存权威 Module                          |
| 同生态多个 manifest                      | 保留文件名字典序遇到的第一个，不合并后续 manifest 的名称和依赖                     |
| Python legacy 配置                    | setup.py 创建 Module，requirements.txt 仅补充其依赖               |
| 无匹配生态                               | ModuleName 和 Dependencies 为空，不继承其他生态数据                   |
| manifest 解析失败                       | ModuleIndex 扫描明确失败，ProjectID 规则不变                        |
| 本地 replace                          | RepoPrefix 保持父仓库，ProjectID 使用子项目相对路径                     |
| 外部依赖                                | 不继承本地 ProjectID                                          |
| Memory/SQLite                       | Scope 筛选结果一致                                             |
| Memory/SQLite ScopeRegistry         | 映射、碰撞、排序、删除及未知 ScopeID 行为一致                              |
| WebUI Project Scope                 | 使用 ScopeID 精确筛选，显示可读 Scope，过期选择安全回退                      |
| 旧路径输入                               | 统一归一化或明确拒绝，不产生双份节点                                       |
| Windows/UNC/symlink 路径              | canonical 后不越界且产生唯一 FilePath                             |
| 不同 Workspace 相同 RepoPrefix/FilePath | 节点和全部 sidecar 完全隔离                                       |
| 索引中途失败                              | 读取方仍看到上一完整快照                                             |
| identity version 不匹配                | 明确拒绝打开并要求全量重建                                            |

## 13. 验收标准

完成后必须满足：

1. 给定同一 canonical repoRoot、ProjectIndex 和 filePath，可确定性重算 `ProjectID`；目录移动按删除旧 Project、创建新 Project
   处理。
2. `ProjectID` 不依赖 module/package name。
3. `RepoPrefix` 是 Workspace 内仓库唯一隔离键，不出现在物理文件路径中。
4. 节点、未解析目标、边和 sidecar 使用一致的 `(WorkspaceID, RepoPrefix, ProjectID)` Scope 规则。
5. Workspace、Repo、Project、Package 查询语义明确且可测试。
6. Memory 与 SQLite 的筛选结果一致。
7. 多 Workspace、多仓库及 RepoPrefix 冲突不会静默覆盖；冲突明确拒绝。
8. ParserContext 能力矩阵与实际语言支持一致。
9. 默认展示使用 `WorkspaceID / RepoPrefix / ProjectID` 的可读 Scope；`ScopeID` 只作为内部精确引用和消歧。
10. 一个 Project 可按 Ecosystem 保存多个权威 Module；同生态多个 manifest 只保留扫描遇到的第一个。

## 14. 2026-08-20 实施验收记录

本次实施已完成 codeindex/parser 工作树内的统一作用域改造：

- `RepoPrefix`、`ScopeID`、`ProjectID`、路径 canonicalization 和 ScopeRegistry 已统一到解析器、索引器、Memory/SQLite 图存储及
  sidecar。
- import binding、ref fact、constant、mtime、coverage、churn、release、blame 均按 ScopeID 隔离；仓库清理和影子加载按
  `(WorkspaceID, RepoPrefix)` 执行。
- 查询、分析、MCP schema、CLI 状态和搜索结果均支持完整 ScopeFilter，并对节点、边和数据流结果执行作用域校验。
- 旧 Gob Meta、旧 SQLite schema/identity version、非作用域 import-binding 接口不再读取或兼容；旧数据库必须重建。
- ModuleIndex 对未匹配生态不再跨生态回退，MyBatis 等 parser 测试已按 ScopeID 节点 ID 合同更新。

验收结果：codeindex 与 parser 全量 `go test ./...`、codeindex 作用域相关竞态测试、`go vet ./...` 和 `git diff --check` 均通过。

- Memory/SQLite 对未知或冲突 ScopeID 写入均拒绝；解析器合成节点会从 ScopeRegistry 或来源节点补齐完整作用域。

11. 所有新增公共结构、筛选接口和路径规则具备单元测试、契约测试和多仓库集成测试。
12. 仓库快照原子发布，identity version 不匹配时拒绝打开并要求全量重建。
13. SQLite `code_scopes` 与 Memory ScopeRegistry 使用同一合同，ScopeID 不可映射到不同 Scope。
14. Node ID 使用短 ScopeID，不重复编码完整 Workspace/Repository/Project 字符串。
15. AI、MCP、CLI 和 WebUI 默认展示可读 Scope，内部短 ID 仅用于精确引用和消歧。

## 14. 推荐决策

最终采用以下方案：

```text
展示层：Workspace → Project → Package
物理路径：repository-relative FilePath
ProjectID：projectRoot 相对 repoRoot 的规范化路径
ModuleName：manifest 声明的逻辑模块名
PkgName：源码级实际包名
RepoPrefix：Workspace 内规范的仓库唯一隔离键
RepoPrefix：Workspace 内规范且唯一的仓库身份
ScopeID：完整 Project Scope 的短内部身份
ModuleIndex：ProjectID → map[Ecosystem]ProjectModule
内部范围：(WorkspaceID, RepoPrefix, ProjectID)
Node ID 范围编码：ScopeID
```

第一优先级不是重写路径，而是先统一 Scope 结构、ProjectID 算法和查询筛选合同；路径清理、存储索引和展示层调整按后续阶段推进。
