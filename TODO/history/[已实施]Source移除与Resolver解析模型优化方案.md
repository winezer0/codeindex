# Source 移除与 Resolver 解析模型优化方案

> 实施状态：已完成（2026-08-27）。Node.Source、Edge.Source、旧常量、兼容投影和 SQLite 旧列均已删除；四模块全量测试、vet、存储
> parity 与真实样例验收通过。索引需要重建，不提供旧数据迁移。

## 一、结论

现有 `Node.Source` 和 `Edge.Source` 应移除，但不能只删除字段。二者复用了同一组常量，却描述不同主体：

- `Node.Source` 描述节点归属、节点产生方式或占位状态；
- `Edge.Source` 主要描述导入边的目标归属和解析结果。

共享的 `Source` 常量同时混合了目标归属、解析状态、解析路径和外部边界：

- `SourceLocal`、`SourceDep`、`SourceStd`：目标所属位置；
- `SourceMiss`、`SourceUnknown`：解析结果；
- `SourceImport`：解析使用的路径或证据。
- `SourceRpc`：外部调用边界；
- `SourceInline`：节点声明或产生方式。

这些语义必须拆分为正交模型。Resolver 应基于作用域、包/模块身份、receiver 和导入绑定完成解析；导入只是证据之一，不能作为本地调用解析的唯一基础。

项目处于开发阶段，本方案不保留旧字段兼容层、不实施数据库迁移。模型切换后直接重建索引和测试基线。

## 二、设计目标

1. 正确支持 Go 同包跨文件、类型成员、显式导入和跨模块调用。
2. 避免不同类、包或模块中的同名方法错误连接。
3. 为 11 种语言保留统一框架，同时允许语言作用域规则不同。
4. 未解析事实保存后续重试所需的信息，不复制大量上下文。
5. 解析结果能够明确表达目标归属、结构关系、状态和证据。
6. 分别迁移 Node 和 Edge 的 Source 语义，禁止再用单一字段表达不同主体的属性。

## 三、数据模型

### 3.1 调用解析上下文

Parser 应为调用事实提供 Resolver 所需的结构化上下文：

```go
type ResolveContext struct {
    Language      Language
    FileID        string
    PackageID     string
    ModuleID      string
    WorkspaceID   string
    ScopeID       string
    EnclosingType string
    EnclosingFunc string
    CalleeName    string
    Qualifier     string
    Receiver      ReceiverInfo
    Arguments     []ArgumentInfo
}
```

`PackageID` 和 `ModuleID` 必须是规范化身份，不能只保存短名称。Go 包可使用完整 import path；其他语言由语言策略生成稳定身份。

### 3.2 目标模块分类

```go
type ModuleClass uint8

const (
    ModuleUnknown ModuleClass = iota
    ModuleLocalProject
    ModuleWorkspace
    ModuleStandardLibrary
    ModuleSystem
    ModuleDependency
    ModuleGenerated
)
```

`ModuleClass` 描述目标声明属于哪里，不表达解析成功与否。HTTP、RPC、消息队列等远程调用属于外部调用模型，不使用 `ModuleClass`
表示。

### 3.3 调用方与目标关系

```go
type TargetRelation uint8

const (
    RelationUnknown TargetRelation = iota
    RelationSameFile
    RelationSameType
    RelationSamePackage
    RelationSameModule
    RelationSameWorkspace
    RelationExternalModule
)
```

`TargetRelation` 通常由 Resolver 在目标确定后计算，不要求 Parser 提前判断。

### 3.4 解析状态

```go
type ResolutionState uint8

const (
    ResolutionUnresolved ResolutionState = iota
    ResolutionResolved
    ResolutionAmbiguous
    ResolutionMissing
    ResolutionExternal
)
```

- `Unresolved`：尚未解析或证据不足；
- `Ambiguous`：多个候选无法安全区分；
- `Missing`：按绑定信息预期存在，但索引中缺失；
- `External`：确认目标位于分析范围之外。

### 3.5 解析证据

```go
type ResolutionEvidence uint32

const (
    EvidenceNone ResolutionEvidence = 0
    EvidenceLexicalScope ResolutionEvidence = 1 << iota
    EvidenceReceiverType
    EvidenceSamePackage
    EvidenceExplicitImport
    EvidenceModuleBinding
    EvidenceWorkspaceIndex
    EvidenceManifest
    EvidenceTypeInference
    EvidenceLSP
    EvidenceHeuristic
)
```

证据采用位标志，因为一次解析可能同时依赖 receiver 类型、导入绑定和工作区索引。现有边的 `Origin` 继续表示最终可信等级，不重复承载详细证据。

### 3.6 导入绑定

```go
type ImportBinding struct {
    LocalName        string
    ImportedName     string
    ModulePath       string
    ResolvedModuleID string
    SyntaxKind       ImportSyntaxKind
    ModuleClass      ModuleClass
    State            ResolutionState
    ResolutionSource BindingResolutionSource
}
```

`ResolutionSource` 表示绑定由 Parser、用户配置、manifest、Go packages、工作区索引或 LSP 等哪个提供者产生。不要再新增含义重复的
`ImportOrigin` 或 `ImportSource`。

### 3.7 外部调用边界

`SourceRpc` 不属于模块分类。RPC、HTTP、消息、数据库和本地代码调用应独立表达：

```go
type CallBoundaryKind uint8

const (
    BoundaryCode CallBoundaryKind = iota
    BoundaryRPC
    BoundaryHTTP
    BoundaryMessage
    BoundaryDatabase
    BoundaryNative
)
```

外部调用边可同时设置：

```text
CallBoundaryKind = RPC
ResolutionState  = External
```

不要将 RPC 服务节点统一分类为普通代码依赖。

### 3.8 节点声明来源

`SourceInline` 描述节点如何产生，不属于模块归属或解析状态：

```go
type DeclarationOrigin uint8

const (
    DeclarationSource DeclarationOrigin = iota
    DeclarationInline
    DeclarationGenerated
    DeclarationSynthetic
)
```

源代码声明、内联声明、生成代码和图构建阶段的合成节点应通过该字段区分。

## 四、Node.Source 与 Edge.Source 的职责拆分

### 4.1 Node.Source

当前 `Node.Source` 同时承担：

- 节点所在模块的归属；
- 节点是否为外部服务；
- 节点是否为内联或合成节点；
- 节点是否为未命中目标的占位节点。

迁移关系为：

| 现有值                                    | 新字段                                                          |
|----------------------------------------|--------------------------------------------------------------|
| `SourceLocal`、`SourceRepo`、`SourcePkg` | `ModuleClass`，具体范围由结构化 scope identity 表达                     |
| `SourceDep`、`SourceStd`                | `ModuleClass`                                                |
| `SourceRpc`                            | `CallBoundaryKind`                                           |
| `SourceInline`                         | `DeclarationOrigin`                                          |
| `SourceMiss`                           | `ResolutionState=Missing`                                    |
| `SourceUnknown`                        | `ModuleClass=Unknown` 或 `ResolutionState=Unresolved`，按真实语义选择 |

节点的工作区、项目、包和作用域关系继续由 `WorkspaceID`、`ProjectID`、`PackageID`、`ScopeID` 表达，不能压缩回一个枚举。

### 4.2 Edge.Source

当前 `Edge.Source` 主要用于导入边的归一化和解析：

- 导入目标属于本地、依赖或标准库；
- 导入刚由 Parser 产生，尚未完成分类；
- 导入解析是否未命中。

迁移关系为：

| 现有值                                    | 新字段或事实                                                   |
|----------------------------------------|----------------------------------------------------------|
| `SourceLocal`、`SourceRepo`、`SourcePkg` | `ImportBinding.ModuleClass` 和目标 scope identity           |
| `SourceDep`、`SourceStd`                | `ImportBinding.ModuleClass`                              |
| `SourceImport`                         | `ImportBinding` + `EvidenceExplicitImport`               |
| `SourceMiss`                           | `ImportBinding.State=Missing`                            |
| `SourceUnknown`                        | `ImportBinding.ModuleClass=Unknown` 或 `State=Unresolved` |
| `SourceRpc`                            | 非导入语义；调用边使用 `CallBoundaryKind`                           |
| `SourceInline`                         | 非边来源语义；目标节点使用 `DeclarationOrigin`                        |

导入分类的权威事实必须是 `ImportBinding`。图上的导入边只引用绑定或保存必要投影，不再自行维护第二份来源状态。

## 五、职责边界

### 5.1 Parser

Parser 负责提取语言事实：

- 调用名、qualifier、receiver 和参数特征；
- 调用所在文件、作用域、类型和函数；
- package/module 身份；
- 显式导入、别名及语言特有绑定；
- receiver 的显式类型和可安全获得的推断类型。

Parser 不负责跨项目候选裁决，不根据同名符号直接确定目标，也不为 Go 同包调用伪造导入。

统一扩展接口建议为：

```go
type ResolutionFactsProvider interface {
    PackageIdentity() PackageIdentity
    ImportBindings() []ImportBinding
    ScopeFacts() []ScopeFact
    ReceiverFacts() []ReceiverFact
}
```

接口统一数据契约，各语言只实现适用的事实，不要求共享错误的作用域规则。

### 5.2 Resolver

Resolver 使用调用上下文、符号索引和语言策略，按以下优先级生成候选：

```text
词法局部作用域
→ 当前类型成员
→ 当前文件声明
→ 语言允许的同包或同模块声明
→ 显式导入绑定
→ 工作区模块
→ 标准库或外部依赖
→ 未解析事实
```

统一 Resolver 负责候选合并、硬约束过滤、证据评分、歧义判断和结果输出；语言策略负责包/模块作用域、导入规则、receiver
绑定、可见性与重载规则。

```go
type LanguageResolutionPolicy interface {
    CollectCandidates(ctx ResolveContext, index SymbolIndex) []Candidate
    EvaluateCandidate(ctx ResolveContext, candidate Candidate) MatchEvidence
}
```

## 六、Go 同包跨文件调用

Go 同一 package 的文件无需互相导入：

```go
// service.go
package order

func Create() {
    save()
}
```

```go
// repository.go
package order

func save() {}
```

Parser 输出调用方完整 `PackageID` 和调用名。Resolver 在相同 `PackageID` 的可见声明中查询，命中后输出：

```text
state       = Resolved
relation    = SamePackage
evidence    = SamePackage
moduleClass = LocalProject
```

该过程不依赖 `ImportBinding`，说明 Resolver 的基础输入是作用域和包/模块身份，导入只是扩展可见范围的一种方式。

## 七、UNRS 未解析事实

UNRS 节点或未解析事实保存重新解析所需的最小信息：

```go
type UnresolvedCallFact struct {
    Name             string
    Qualifier        string
    ReceiverType     string
    FileID           string
    PackageID        string
    ModuleID         string
    ScopeID          string
    ImportBindingIDs []BindingID
    State            ResolutionState
    Reason           UnresolvedReason
}
```

导入绑定集中存储，UNRS 只保存绑定 ID，避免在每个调用节点复制导入表。

不同类型存在同名方法时，Resolver 必须优先使用以下硬约束：

- receiver 类型；
- qualifier 对应的导入绑定；
- package/module 身份；
- 静态或实例方法属性；
- 参数数量、签名和可见性。

关键约束不足时输出 `Ambiguous`，不得直接连接全部同名方法或任意选择一个目标。

## 八、Source 移除策略

本项目不做旧版本兼容，采用一次性模型切换：

1. 添加 `ModuleClass`、`TargetRelation`、`ResolutionState`、`ResolutionEvidence`、`CallBoundaryKind` 和 `DeclarationOrigin`。
2. 完善 package/module identity、导入绑定和调用上下文。
3. 将 importlink、Resolver、图构建和查询逻辑切换到新字段。
4. 先迁移 `Node.Source`：模块归属进入 `ModuleClass`，外部边界进入 `CallBoundaryKind`，节点产生方式进入 `DeclarationOrigin`
   ，占位状态进入 `ResolutionState`。
5. 再迁移 `Edge.Source`：导入归属和状态进入 `ImportBinding`，调用关系和解析证据进入对应边字段。
6. 将 `SourceMiss/Unknown` 按具体主体拆分，禁止继续把“外部目标”和“解析失败”视为同一状态。
7. 修改 `IsExternalSource`、`IsKnownExternal`、`IsLocalRepoSource` 等调用方，使其基于新字段分别判断。
8. 删除 `Node.Source`、`Edge.Source`、Source 常量、规范化函数、序列化逻辑、数据库列和全部读取分支。
9. 重建 SQLite 索引、快照、fixture 期望和质量基线，不编写旧数据迁移代码。

删除前应通过静态搜索确认 `Source` 使用点归零，禁止留下由新字段反向推导 `Source` 的长期兼容逻辑。

## 九、实施顺序

### 阶段一：模型与索引基础

1. 定义六个正交模型及其序列化格式。
2. 统一规范化 `PackageID`、`ModuleID` 和 `WorkspaceID`。
3. 扩展符号索引，使其支持按 package/module、类型和名称查询。
4. 完善导入绑定的模块分类和解析状态。

### 阶段二：Resolver 切换

1. 建立统一候选生成和裁决流程。
2. 接入语言策略，优先实现 Go、Java、Python 和 TypeScript 后端场景。
3. 将 UNRS 重试解析接入相同流程，禁止维护第二套解析逻辑。
4. 加入歧义输出和硬约束过滤。

### 阶段三：分别删除 Node.Source 和 Edge.Source

1. 迁移节点外部分类、节点位置规范化、图查询和展示，删除 `Node.Source`。
2. 迁移 importlink、图边构建、边属性存储和查询，删除 `Edge.Source`。
3. 删除共享 Source 常量、辅助函数和 metadata 提升逻辑。
4. 重建测试数据与索引。
5. 检查 11 种语言的编译、单元测试和跨文件回归。

### 阶段四：真实项目评估

使用 `mgsast/testdata` 和真实业务项目统计：

- 同文件、同类型、同包和跨模块调用的应报数量；
- 漏报、误报和歧义数量；
- UNRS 数量及成功回填比例；
- receiver、导入和 package/module 证据的命中贡献；
- 索引内存和 Resolver 耗时变化。

仅依据实测漏报和误报选择后续增强方向，不为缺少真实样本的动态特性提前增加复杂度。

## 十、验收标准

1. Go 同包跨文件无 import 调用可以稳定解析。
2. 显式导入别名和同名类型不会跨包误连。
3. receiver 信息充分时能够区分不同类的同名方法。
4. 证据不足时保留 `Ambiguous` 或 `Unresolved`，不生成伪确定边。
5. `Node.Source`、`Edge.Source`、Source 常量及辅助函数的定义、存储和使用点全部删除。
6. 11 种语言现有测试通过，核心语言新增作用域和导入回归测试。
7. `mgsast/testdata` 与真实项目评估不存在不可接受的漏报、误报退化。
8. 新模型未显著增加单调用事实的重复存储和索引内存。
9. RPC 等外部边界与依赖模块能够明确区分，内联节点与普通源码节点能够明确区分。

## 十一、最终原则

> Parser 保存语言事实，Resolver 根据作用域和绑定完成解析；导入只是建立可见性的方式之一。目标归属、结构关系、解析状态和解析证据必须分别表达。
