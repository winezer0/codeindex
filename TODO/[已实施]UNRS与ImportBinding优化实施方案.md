# UNRS 与 ImportBinding 优化实施方案

## 1. 背景

当前解析链路已经具备以下能力：

```text
parser 产生 ToNode、Edge 和 ImportBindingFact
    -> Indexer 持久化节点、边和 import binding
    -> enrich 建立 import/module/file 关系
    -> resolver/calltarget 将可确认的 UNRS 目标重定向到真实 NODE
```

现有主要问题不是缺少 ImportBinding 查找，而是部分字段承担了多种语义：

1. UNRS 中的位置既被理解为引用位置，又容易被误认为目标定义位置；
2. `ImportBindingFact.ImportedName`、`MetaImportedName` 和 `ToNode.Name/Method` 在部分调用路径中混用；
3. resolver 和 callfilter 通过 `ToNode.FilePath` 等间接条件推断目标类别；
4. 同一未知符号的多个引用缺少稳定的符号级聚合键；
5. Edge 缺少统一列号时，同一行的重复调用可能无法稳定区分。

项目处于开发阶段，本方案不实现旧数据迁移和旧字段兼容。完成修改后删除现有索引并全量重建。

### 1.1 当前分支基线

当前 `refactor/edge-emitter` 分支已经完成 parser 的 Edge 构造层收敛，后续实施必须以此为前提：

1. 生产代码统一通过已有 `*NodeEmitter` 的 `Node(NodeSpec)` 和 `Edge(EdgeSpec)` 构造节点、边；
2. `PrepareNode`、`PrepareEdge`、`MakeEdge` 和 `MakeEdgeWithMeta` 已移除，不得重新引入兼容入口；
3. 已知的 `Meta`、`Vias`、跨文件 `SourceFile` 和其他边属性应在构造 `EdgeSpec` 时提供；
4. UNRS 目标统一从 `ToNode` 生成 canonical ID，动态推导阶段只允许对已经构造的 Edge 做后处理；
5. 本方案不再重复安排 Edge 构造 API 迁移，重点转向 `SourceCol`、ImportBinding 语义和跨包存储/解析一致性。

## 2. 目标

1. 明确 NODE、UNRS、Edge 和 SymbolKey 的职责；
2. 固定 ImportBinding 与调用目标字段的唯一语义；
3. 统一基于 ImportBinding 的目标查找入口；
4. 保留源码引用实例，避免不同作用域和调用点被错误合并；
5. 为 resolver 缓存、候选聚合和 LLM 批处理提供稳定 SymbolKey；
6. 保证 parser、separser、Memory Graph 和 SQLite Graph 行为一致。

## 3. 最终数据模型

### 3.1 NODE

NODE 表示已经确认并可持久化的语义实体，使用 canonical `NODE::` ID。

### 3.2 UNRS

UNRS 表示一个尚未解析的引用实例，而不是持久化节点：

```text
caller/route --Edge--> UNRS occurrence
```

UNRS 只能出现在未解析边的 `Edge.To`，不得作为持久化 Node，也不得作为普通关系的 `Edge.From`。

源码产生的 UNRS 保留引用位置：

- `FilePath`：引用表达式所在文件；
- `StartLine`：引用表达式所在行；
- `StartCol`：引用表达式所在列。

这些字段不是目标函数或方法的定义位置。标准库、外部 API、LLM 推测和其他非源码 synthetic 目标允许没有位置，但必须提供
`Origin`、`MetaSynthetic`、`MetaResolverReason` 或 `ResolutionEvidence`。

### 3.3 Edge

Edge 表示关系和关系发出位置：

- `SourceFile`：关系发出文件；
- `Line`：关系发出行；
- `SourceCol`：关系发出列；当前 parser 的 `EdgeSpec` 和 `Edge` 尚未统一提供，仍需新增；
- `Origin`：关系来源；
- `ResolutionState`：解析状态；
- `ResolutionEvidence`：解析证据。

`EdgeKey` 必须包含 `SourceCol`，避免 `foo(); foo()` 这类同一行相同调用被错误去重。

### 3.4 SymbolKey

SymbolKey 是从 UNRS 派生的语义聚合键，不替代 `Edge.To`，第一阶段不持久化。

新增统一函数：

```go
func UnresolvedSymbolKey(target ToNode) string
```

严格 SymbolKey 包含：

- Language；
- NodeKind；
- PkgName；
- TypeName；
- Name；
- Method；
- ArgCount；
- ScopeID。

不包含 `FilePath`、`StartLine`、`StartCol`。它只用于 resolver 内存缓存、候选聚合、统计、UI 分组和 LLM 批处理，不得单独作为确定性绑定依据。

## 4. ImportBinding 字段契约

### 4.1 ImportBindingFact

字段语义固定为：

| 字段                    | 唯一语义                                        |
|-----------------------|---------------------------------------------|
| `LocalName`           | 源码中的本地绑定名或 alias                            |
| `ImportPath`          | 完整且规范化的模块或包路径                               |
| `ImportedName`        | 显式导入的符号，仅 named/default symbol import 使用    |
| `DeclaredPackageName` | 模块实际声明的包名；当前 parser fact 尚未完整提供，不能由 Indexer 直接用 `ImportedName` 代填 |
| `BindingKind`         | package/named/default/dot/side-effect 等导入方式 |
| `StartLine/StartCol`  | import 声明位置                                 |

Go 包命名空间导入示例：

```go
import mux "github.com/gorilla/mux"
```

```text
LocalName=mux
ImportPath=github.com/gorilla/mux
ImportedName=""
BindingKind=package
```

Python 显式符号导入示例：

```python
from pkg import foo as bar
```

```text
LocalName=bar
ImportPath=pkg
ImportedName=foo
BindingKind=named
```

### 4.2 调用目标

调用目标字段固定为：

| 字段                    | 唯一语义                |
|-----------------------|---------------------|
| `ToNode.Name`         | 函数或符号名称             |
| `ToNode.Method`       | 方法名称                |
| `ToNode.TypeName`     | receiver 类型         |
| `ToNode.PkgName`      | 规范包路径，不允许保存本地 alias |
| `MetaImportLocalName` | 源码使用的 import alias  |
| `MetaImportPath`      | 规范 import path      |

普通调用边不得使用 `MetaImportedName` 保存函数或方法名。目标符号必须从 `ToNode.Name/Method` 获取。

```go
mux.HandleFunc(...)
```

应生成：

```text
ToNode.Name=HandleFunc
MetaImportLocalName=mux
MetaImportPath=github.com/gorilla/mux
```

禁止生成：

```text
MetaImportedName=HandleFunc
ToNode.PkgName=mux
```

## 5. 统一查找流程

最终解析流程：

```text
Edge.To
    -> ParseUnifiedNodeID
    -> 从 ToNode.Name/Method 获取目标符号
    -> 从 MetaImportLocalName 获取本地绑定名
    -> 匹配当前文件和 ScopeID 下的 ImportBindingFact.LocalName
    -> 得到 ImportPath 和显式 ImportedName
    -> 构造 import/receiver/scope 约束
    -> resolveImportedSymbol
    -> 唯一命中时原子重定向 Edge.To
```

解析结果规则：

- 唯一且满足全部约束：重定向到 canonical NODE；
- 多候选：保留 UNRS，写入 `CandidateEvidence`；
- 无候选：保留 UNRS，写入 `ResolverReason`；
- 弱候选不得生成 confirmed 目标；
- dynamic call 不进入普通 calltarget 强绑定流程。

### 5.1 applyImportBinding

职责严格限制为：

```text
LocalName -> ImportPath
```

不得负责：

- 从 `MetaImportedName` 猜测调用方法；
- 修改目标方法名；
- 通过全局同名节点直接确认目标。

### 5.2 resolveImportedSymbol

职责严格限制为：

```text
ImportPath + ToNode.Name/Method + receiver/scope constraints -> NODE
```

### 5.3 resolveByName

仅作为最后回退，必须保留 language、workspace、repository、scope、receiver/type 和可达路径约束。多候选只能作为证据保存。

### 5.4 阶段边界

保持以下唯一职责：

```text
parser            AST 与单文件局部解析
separser          正则、配置和框架补充
Indexer Phase 1   持久化 Node、Edge 和 ImportBindingFact
enrich            import/module/file 链接
resolver/calltarget  跨文件 UNRS 调用目标解析
```

不得在 enrich 中增加第二套普通 UNRS 调用目标解析。

## 6. 实施任务

### 6.1 basetypes

1. **部分完成**：保留 `ImportBindingFact` 规范化和校验，但补充 `DeclaredPackageName`，修正字段默认值；
2. **部分完成**：固定 import metadata 常量语义，并区分 import/re-export 元数据和普通调用元数据；
3. **待完成**：给 `Edge` 增加 `SourceCol`；
4. **待完成**：将 `SourceCol` 加入 `EdgeKey`、规范化、序列化和去重；
5. **待完成**：实现 `UnresolvedSymbolKey`；
6. **部分完成**：继续补充 UNRS 来源和位置一致性校验；
7. **已完成基线**：所有 parser 产生的 UNRS ID 必须通过 `ToNode.ToNodeID()` 生成。

### 6.2 parser

Edge 构造 API 迁移已经完成，本阶段不得重新引入 `Prepare*` 或旧构造函数。后续只处理以下语义：

逐语言检查：

1. `ImportBindingFact.ImportedName` 是否只表达 import 声明，并补充 `DeclaredPackageName`；
2. 普通调用边不得写入 `MetaImportedName`；import/re-export 边和动态推导候选中的使用必须单独分类审计；
3. `ToNode.PkgName` 是否错误保存 alias；
4. source-derived UNRS 是否具有准确引用位置；
5. Edge 是否填充 `SourceFile/Line/SourceCol`；
6. 单文件 endpoint、receiver、value reference 解析是否继续使用正确引用上下文；
7. 所有边属性是否在 `EdgeSpec` 阶段提供，避免构造后补写已知信息。

优先修改 Go，然后覆盖 JavaScript/TypeScript、Python、Java、C#、PHP、Ruby 和 Rust。

### 6.3 separser

1. unresolved handler 使用 `ToNode` 生成标准 UNRS；
2. handler 名称只进入 `ToNode.Name/Method`；
3. 路由注册表达式位置进入 UNRS 引用位置和 Edge；
4. 不使用 `MetaImportedName` 保存 handler 名；
5. 使用 `route -> RouteToHandler -> UNRS`；
6. 禁止生成 `UNRS -> Provides -> route`；
7. resolver 确认 handler 后补齐并去重 `Provides` 与 `RouteToHandler`。

### 6.4 Indexer 与存储

1. 保持 `ImportBindingFact` 独立持久化；
2. 不将 UNRS 物化为 Node；
3. 为 Edge 增加 `SourceCol` SQLite 字段和索引映射；
4. 检查 crash-pool 返回路径是否完整携带 `ImportBindingFacts`；
5. 不在 Indexer 中重新推断 import alias 或目标名称；
6. 修改完成后删除旧索引并全量重建，不编写迁移。

### 6.5 resolver/calltarget 与 callfilter

1. `newResolutionRequest` 只从 `ToNode.Name/Method` 读取目标符号；
2. `applyImportBinding` 只执行 alias 到 ImportPath 的绑定；
3. 删除普通调用边对 `MetaImportedName` 的读写；
4. `resolveImportedSymbol` 使用规范包路径和结构化约束；
5. callfilter 不再通过 `ToNode.FilePath` 间接判断 import、builtin 或 local 语义；
6. 使用 `TargetModuleClass`、`ResolutionEvidence` 和 ImportConstraint 等显式字段；
7. ResolverContext 增加基于严格 SymbolKey 的内存索引；
8. SymbolKey 缓存命中后仍需验证当前 edge 的 import、scope 和 receiver 约束。

### 6.6 semantic、mgsast 与其他图消费层

#### semantic

1. 审计 Edge clone、替换、enrich 和重索引逻辑，确保保留 `SourceCol`；
2. 更新使用 `EdgeKey` 的比较、排序、snapshot 和去重测试；
3. 不把 UNRS 当作已确认 Node 或普通关系的 `Edge.From`；
4. 如不直接生产 ImportBinding，可只做消费端适配和回归验证。

#### mgsast

1. 完成 `SourceCol` 在 GraphEdge、SQLite、快照、遍历和 Web UI 输出中的映射；
2. 更新图遍历、边排序、路径 key 和去重逻辑；
3. 检查 UNRS 的识别仍基于 canonical target 语义，不依赖旧字符串拼接；
4. 更新图提供器、SQLite 和审计流测试。

#### 必须同步修改的公共变更

以下变更不能只提交 parser：

| 公共变更 | 同步包 |
|---|---|
| `Edge.SourceCol` | parser、codeindex、semantic、mgsast |
| `EdgeKey` 增加列号 | parser、codeindex、semantic、mgsast |
| `ImportBindingFact` 字段契约 | parser、codeindex |
| 普通调用移除 `MetaImportedName` | parser、codeindex 及相关测试 |
| `UnresolvedSymbolKey` | parser/basetypes、codeindex/resolver |
| SQLite Edge schema 变化 | codeindex、mgsast |

## 7. 删除项

开发阶段直接删除以下旧行为：

1. 普通调用边写入 `MetaImportedName`；
2. resolver 从调用边 `MetaImportedName` 回退目标名称；
3. 将本地 alias 写入 `ToNode.PkgName`；
4. 依赖旧字段语义的测试夹具；
5. 手工拼接 `NODE::` 或 `UNRS::`；
6. 旧 SQLite schema 和数据迁移兼容代码。

## 8. 测试计划

### 8.1 ImportBinding

覆盖：

- Go 默认包导入、alias import、dot import；
- Python named import、alias import；
- JavaScript/TypeScript default、named、namespace import；
- alias shadowing；
- 两个末级目录同名的不同包；
- 不同 ScopeID 使用相同 alias；
- ImportBinding 持久化和重新加载。

### 8.2 UNRS 与 Edge

覆盖：

- 同一符号不同文件；
- 同一文件不同调用行；
- 同一行两个相同调用；
- 同名函数不同 scope；
- 同名方法不同 receiver；
- 有位置的源码 UNRS；
- 无位置的 synthetic UNRS；
- 路由 handler UNRS；
- dynamic call 不被普通 resolver 强绑定。

### 8.3 Resolver

验证：

- alias 到 ImportPath 再到唯一目标；
- 唯一候选正确 retarget；
- 多候选保持 UNRS；
- 无候选保持 UNRS；
- CandidateEvidence 和 ResolverReason 完整；
- ImportPath 不匹配时禁止全局误绑定；
- resolved Edge 保留原始调用位置；
- Memory Graph 与 SQLite Graph 结果一致。

### 8.4 SymbolKey

验证：

- 不同位置且严格语义相同的 UNRS 得到同一 SymbolKey；
- 不同包路径、receiver type 或 ScopeID 得到不同 SymbolKey；
- SymbolKey 不改变 `Edge.To`；
- SymbolKey 不参与 Edge 去重；
- 缓存结果应用前重新验证 edge 约束。

完整、可复用和跨文件 fixture 按项目规范放入 `vulndemo`，模块内仅保留孤立单元测试数据。

## 9. 实施顺序与提交拆分

parser 的 Edge 构造迁移不再作为本方案提交。建议按以下阶段提交，公共模型变更阶段需要同步修改消费端以保持可编译：

1. `refactor: complete import binding and edge occurrence contracts`：parser/basetypes、codeindex 存储模型；
2. `feat: preserve edge source columns`：parser、codeindex、semantic、mgsast 全链路；
3. `refactor: separate imported symbol metadata from call targets`：parser 与 codeindex resolver/callfilter；
4. `refactor: unify import-aware call target resolution`：codeindex resolver/calltarget；
5. `test: cover import bindings unresolved targets and symbol keys`：四包联合测试和 fixture 清理。

实施过程中持续更新相关包的 `implementation-notes.md`，记录字段语义、包职责和必要取舍。

## 10. 验证命令

测试前确认固定缓存：

```powershell
$env:GOCACHE = 'C:\ISEC\Deving\mgcodesec\go-build'
$env:GOMODCACHE = 'C:\ISEC\Deving\mgcodesec\gomod'
go env GOCACHE GOMODCACHE
```

依次执行相关包测试，最后执行工作区测试：

```powershell
.\script\go-test-workspace.ps1 -Short -CountOne
.\script\go-test-workspace.ps1 -CountOne
```

快速测试结果需说明跳过类别，完整测试作为最终验收标准。

## 11. 验收标准

1. 普通调用边不再读写 `MetaImportedName`；
2. `ImportBindingFact.ImportedName` 只有 import 声明语义；
3. `ToNode.PkgName` 不保存本地 alias；
4. source-derived UNRS 保留准确引用位置；
5. synthetic UNRS 可以无位置，但必须有来源和原因；
6. 同一行多个调用不会被错误去重；
7. ImportBinding 唯一命中且满足约束时才能将 UNRS 重定向为 NODE；
8. 多候选不得产生 confirmed 目标；
9. SymbolKey 仅用于内存聚合，不改变图身份；
10. UNRS 不进入 Node 表，也不作为普通关系的 `Edge.From`；
11. parser、separser、Memory Graph 和 SQLite Graph 结果一致；
12. 删除旧索引后全量索引、快速测试和完整测试通过。
