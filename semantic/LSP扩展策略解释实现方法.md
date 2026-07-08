# LSP 扩展策略解释实现犯法

## 一、背景与目标

当前 `internal/semantic/lspprovider` 采用的是一套通用的 LSP 落边流程，但不同 LSP Provider 返回的结果语义并不一致：

- 同样是 `textDocument/references`，不同语言服务器返回的位置粒度、调用/引用区分、类型层级支持程度不同。
- 同样是 `textDocument/implementation`，有的 Provider 会返回准确实现位置，有的会退化为普通引用或直接空结果。
- 同样是 `callHierarchy/typeHierarchy`，不同语言服务器支持能力不同，且同一 Provider 在不同语言下行为也不一致。

因此，需要引入一个**Provider + Language 双维度策略层**，将“LSP 结果怎么解释”和“结果应该确认成什么边”从通用 phase 中剥离出来。

本设计目标：

1. 将语言差异、Provider 差异显式建模。
2. 保留通用的边确认算法，例如“唯一候选确认 + 确认优先、失败再新增”。
3. 将 `calls / types / impl / references` 等 phase 的语义解释从硬编码迁移到策略层。
4. 策略代码放到独立目录，便于按 Provider 和语言分别演进。

---

## 二、当前问题分析

### 2.1 当前实现的特征

当前 `lspprovider` 的 phase 主要是：

- `enrich_phase_calls.go`
- `enrich_phase_types.go`
- `enrich_phase_impl.go`
- `enrich_phase_refs.go`

这些 phase 直接在通用层中处理 LSP 返回结果，并通过如下方式落边：

- 先尝试确认已有边
- 确认失败则新增边
- 在引用阶段做一些通用分类，例如 `references / reads / member_of`

### 2.2 问题

这种结构存在两个问题：

1. **Provider 差异未显式表达**
   - 例如 `clangd`、`typescript-language-server`、`phpactor`、`intelephense`、`rust-analyzer` 的返回规则不同。
   - 当前代码很难在不修改通用 phase 的情况下，对某一个 Provider 做专门处理。

2. **语言差异被写死在通用逻辑里**
   - 例如把 `references` 是否提升为 `calls`，这不是所有语言都适用。
   - `extends / implements` 的识别依赖具体语言语法和 LSP 返回模式。

所以，需要引入一个新的“策略层”，把“怎么解释结果”与“怎么确认边”分开。

---

## 三、建议的新结构

### 3.1 目录结构

建议新增目录：

- `internal/semantic/lspprovider/策略包/`

并在其下按 Provider 进一步拆分子包：

- `internal/semantic/lspprovider/策略包/default/`
- `internal/semantic/lspprovider/策略包/clangd/`
- `internal/semantic/lspprovider/策略包/typescript-language-server/`
- `internal/semantic/lspprovider/策略包/phpactor/`
- `internal/semantic/lspprovider/策略包/intelephense/`
- `internal/semantic/lspprovider/策略包/pyright/`
- `internal/semantic/lspprovider/策略包/jdtls/`
- `internal/semantic/lspprovider/策略包/omnisharp/`

> 说明：这里的“策略包”先作为设计名使用，实际目录名可根据 Go 命名规范在落地时改成英文，例如 `strategies`。

### 3.2 分层职责

建议分三层：

#### A. 通用确认层

位置建议：`internal/semantic/enrich/`

职责：

- 提供“唯一候选确认”的公共认领算法
- 根据 `fromID / toID / line / kind / hints` 对候选边打分
- 只在“唯一最高分”时确认，否则返回 `nil`
- 失败后由上层新增边

这是跨语言共用的基础能力。

#### B. LSP 通用流程层

位置建议：`internal/semantic/lspprovider/`

职责：

- 管理 LSP 生命周期、请求、缓存、文档打开/关闭
- 执行 `calls / types / impl / references` 等 phase
- 调用语言策略层生成 `EdgeKind`、认领参数、fallback 规则

#### C. Provider + Language 策略层

位置建议：`internal/semantic/lspprovider/策略包/<provider>/`

职责：

- 决定某个 LSP 返回结果应解释成什么边类型
- 决定该 Provider 在该语言下是否支持 `references -> calls` 重分类
- 决定 `definition / implementation / hierarchy` 的 fallback 规则
- 为通用确认器提供 hint，例如：
  - 目标节点类型
  - owner / module hint
  - 行号容差

---

## 四、核心接口设计

### 4.1 统一策略接口

建议定义统一接口，例如：

```go
type SemanticStrategy interface {
    Name() string
    Match(providerName string, language string) bool

    ClassifyReference(ctx ReferenceContext) basetypes.EdgeKind
    BuildClaimSpec(ctx ClaimContext) enrich.ClaimSpec
    ShouldPromoteReference(ctx ReferenceContext) bool
}
```

如果后续希望拆细，也可以拆成：

- `ReferenceStrategy`
- `ClaimStrategy`
- `PromotionStrategy`

但建议先保持一个总接口，方便统一调度。

### 4.2 上下文对象

#### ReferenceContext

用于 `references` 阶段：

```go
type ReferenceContext struct {
    ProviderName string
    Language     string
    FromNode     *basetypes.Node
    TargetNode   *basetypes.Node
    Edge         *basetypes.Edge
    RefPath      string
    RefLine      int
    SourceLine   string
}
```

#### ClaimContext

用于构建认领参数：

```go
type ClaimContext struct {
    ProviderName string
    Language     string
    FromNode     *basetypes.Node
    ToNode       *basetypes.Node
    Kind         basetypes.EdgeKind
    Line         int
}
```

### 4.3 策略注册中心

建议提供：

```go
func ResolveStrategy(providerName, language string) SemanticStrategy
```

策略匹配优先级建议：

1. `provider + language` 精确匹配
2. `provider` 默认策略
3. `language` 默认策略
4. 全局默认策略

这样可以做到：

- `clangd + c`
- `clangd + cpp`
- `typescript-language-server + js`
- `typescript-language-server + ts`
- `intelephense + php`
- `phpactor + php`

都可以有独立策略。

---

## 五、Provider 调用方案配置

### 5.1 配置思路

当前 Provider 创建方式是：

- `lspprovider.NewProviderFromConfig(...)`
- `scip.NewProviderFromConfig(...)`

建议新增策略绑定配置，例如：

```go
type SemanticPolicyConfig struct {
    ProviderName string
    Language     string
    StrategyName  string
    Enabled      bool
}
```

或直接在现有 Provider 配置中增加：

```go
Strategy string
```

### 5.2 调用流程

建议在 `Provider.Enrich` 内：

1. 读取当前 `ProviderName + Language`
2. 解析得到 `SemanticStrategy`
3. phase 执行时把上下文传入策略层
4. 策略层输出：
   - `EdgeKind`
   - `ClaimSpec`
   - 是否允许 promotion
5. 通用确认器负责落边

### 5.3 伪代码

```go
strategy := ResolveStrategy(p.Name(), lang)

ctx := ReferenceContext{
    ProviderName: p.Name(),
    Language:     lang,
    FromNode:     fromNode,
    TargetNode:   targetNode,
    RefPath:      refPath,
    RefLine:      refLine,
}

kind := strategy.ClassifyReference(ctx)
if kind == "" {
    return
}

claim := strategy.BuildClaimSpec(ClaimContext{...})
if enrich.ClaimBestStubCandidate(g, claim) != nil {
    return
}

enrich.AddSemanticEdge(...)
```

---

## 六、语言层代码组织建议

### 6.1 默认策略

放在：

- `internal/semantic/lspprovider/策略包/default/`

处理最保守的通用逻辑：

- `references` 默认仍是 `references`
- `local` -> `reads`
- `method` -> `member_of`
- 不主动把 `references` 提升成 `calls`

### 6.2 clangd 策略

放在：

- `internal/semantic/lspprovider/策略包/clangd/`

适用：C / C++

可做：

- `references` 在函数调用语境下提升为 `calls`
- `callHierarchy` 不可用时，使用 `definition + references` fallback
- 调用通用认领器时提供：
  - `ExpectedKinds: function/method`
  - 行号
  - owner hint

### 6.3 TypeScript/JavaScript 策略

放在：

- `internal/semantic/lspprovider/策略包/typescript-language-server/`

可做：

- `extends / implements` 语法位置重分类
- monorepo / tsconfig / path mapping 下的结果归一化

### 6.4 PHP 策略

放在：

- `internal/semantic/lspprovider/策略包/intelephense/`
- `internal/semantic/lspprovider/策略包/phpactor/`

可做：

- `intelephense`：更偏 `references` 重分类和 fallback
- `phpactor`：更偏 `definition / implementation` 确认

### 6.5 Java / C# / Kotlin / Python / Rust 等

同样按 Provider 分策略包，结合各自 LSP 结果差异做定制。

---

## 七、对 SCIP 语义解析器的分析

### 7.1 SCIP 是否也存在同样问题

**存在，但程度比 LSP 低。**

SCIP 比 LSP 更结构化，因为它把语义结果统一成 `Occurrence`、`Symbol`、`Relationship` 这类离线中间表示；但它仍然存在明显的 Provider 差异，例如 `scip-go`、`scip-typescript`、`scip-python`、`scip-java`、`scip-dotnet` 的输出结构并不完全一致。
### 7.2 SCIP 的策略层应该解决什么

SCIP 层建议做的不是“调用 LSP”，而是：

- 按 SCIP Provider 类型解释符号格式
- 解释 occurrence roles
- 解释 relationship 语义
- 处理“definition/occurrence/relationship”映射差异
- 为 `claimEdge` 提供更强的确认 hint

### 7.3 SCIP 是否需要独立 Provider 策略

**需要。**

原因：

1. **不同 SCIP 索引器输出格式不同**
   - `scip-go` 和 `scip-java` 的 symbol / relationship 行为不一样

2. **SCIP 的符号和 LSP 的语义来源不同**
   - LSP 是在线查询
   - SCIP 是离线索引结果
   - 前者更适合 phase + 策略，后者更适合“索引结果解释 + 认领策略”

3. **scip 也需要按 Provider 适配**
   - 例如：Go、TS、Python、Java、C# 的关系字段、符号前缀、外部符号处理方式都不同

### 7.4 建议的 SCIP 策略结构

建议也建立：

- `internal/semantic/scip/strategies/`
- `internal/semantic/scip/strategies/go/`
- `internal/semantic/scip/strategies/typescript/`
- `internal/semantic/scip/strategies/python/`
- `internal/semantic/scip/strategies/java/`
- `internal/semantic/scip/strategies/dotnet/`

SCIP 策略层重点职责：

- 解析 `occ.Symbol` 的命名模式
- 解释 `SymbolRoles`
- 识别 `relationships`
- 决定某个 `Occurrence` 应落成什么边
- 决定是否使用公共评分认领器

### 7.5 SCIP 与 LSP 策略层的区别

- **LSP 策略层**：负责“在线结果怎么解释”
- **SCIP 策略层**：负责“离线索引怎么解释”

两者形式不同，但都应该遵循同一原则：

- Provider + Language 分层
- 通用确认器复用
- 语言特化放策略层

---

## 八、推荐落地顺序

### 第一步：先落通用确认器

已经完成的方向是正确的：

- `internal/semantic/enrich` 的公共评分认领器
- 唯一候选确认
- 确认优先、失败再新增

### 第二步：在 `lspprovider` 中引入策略接口

先不拆太多实现，只建立接口和默认策略。

### 第三步：先做 clangd / C++ 策略

因为它最能暴露 `references -> calls` 的差异，也最能验证策略层价值。

### 第四步：把 SCIP 也改造成策略化

后续再根据 `scip-go`、`scip-typescript` 等索引器补策略。

---

## 九、结论

本次设计建议将语义处理拆成三层：

1. **通用确认层**：负责唯一候选确认与边认领
2. **LSP / SCIP 通用流程层**：负责请求、索引、调度
3. **Provider + Language 策略层**：负责解释不同 LSP / SCIP 的结果语义

其中：

- `lspprovider` **必须**引入显式的 Provider+Language 策略层
- `scip` **也应该**引入独立的 Provider 策略层，但实现优先级可后置；当前已能看到按 Provider / Language 解释 `Occurrence` 与 `relationships` 的需求，后续若继续增强 `scip-go`、`scip-typescript` 等差异化处理，就需要正式拆分策略包。
- 两者都可以复用 `internal/semantic/enrich` 的公共认领器

这样可以把“通用能力”和“特化逻辑”分离，避免 phase 文件继续膨胀，也便于后续按语言逐步增强。
