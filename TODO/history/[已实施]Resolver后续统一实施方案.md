# Resolver 后续统一实施方案

## 实施结果（2026-08-27）

本方案已按阶段实施：

1. `resolution` 使用纯运行时 `ImportConstraint`，不再依赖 `graph_store`；
2. 调用候选统一进入单调决策，支持收窄、显式扩大、冲突、截断和幂等状态；
3. `Decision.Apply` 返回结构化应用结果，确定边会清理旧候选元数据；
4. Resolver 改为每次返回 `RunResult`，解析耗时与 Pipeline 总耗时分离，同一实例并发执行有明确串行边界；
5. 包结构和规模治理完成，相关生产包均不超过 15 个文件，单文件不超过 400 行。

包迁移映射：

| 原职责            | 实施后位置                  | 说明                                  |
|----------------|------------------------|-------------------------------------|
| 公共构造、DTO 与稳定入口 | `resolver`             | 仅保留门面和类型别名                          |
| 调用目标上下文、索引与编排  | `resolver/calltarget`  | 保持内部状态内聚，避免公开宽 `ResolverContext` 接口 |
| 纯候选/确定决策       | `resolver/resolution`  | 不依赖图存储                              |
| 图质量统计          | `resolver/quality`     | 仅依赖图只读接口                            |
| 并发行为分类         | `resolver/concurrency` | 独立只读能力                              |
| 图转换阶段          | `resolver/passes`      | 保持既有边界，并拆分超长 external-call 文件       |
| 跨仓解析           | `resolver/crossrepo`   | 保持既有独立包                             |

`receiver`、`symbol`、`synthetic` 规则暂不继续拆成独立包：当前规则共享紧密的索引上下文，强行拆分会暴露宽接口，违反本方案 8.3
的停止条件。它们作为 `calltarget` 内部实现保留，不对外形成反向依赖。

验证结果：parser 全量 2505 项、codeindex 全量 2417 项通过；Resolver 关键包与 parser/basetypes
竞态测试通过；parser、semantic、codeindex 的 `go vet ./...` 通过；前端构建通过。工作区脚本中的 parser、semantic、codeindex
均通过。mgsast 当前提交 `b2076091` 仍因 `skills.go` 缺少 `encoding/hex` 导入而无法完成全量 Go 测试和
vet；该问题在主工作区已有未提交修正，不属于本方案分支，未将其混入本次改动。

## 一、目标与实施结论

当前 Resolver 已具备可用的运行时请求、候选决策、单调候选收敛和最终质量统计。后续目标不是重建 Resolver 或增加独立 UNRS
表，而是完成架构收口：

1. 消除 `resolver/resolution` 对持久化模型的反向依赖；
2. 让所有“调用目标候选”通过同一决策契约更新调用边；
3. 区分调用候选、导入候选和路由候选，禁止因复用 `MetaCandidateIDs` 而错误合并；
4. 将单次运行指标从 `Resolver` 的共享可变状态中移出；
5. 按稳定业务能力治理 Resolver 包规模；
6. 用真实项目的漏报、误报、耗时和内存数据决定后续增强。

目标链路：

```text
Parser / Graph facts
        ↓
Request adapter
        ↓
resolution.Request
        ↓
Call-target providers
        ↓
Decision adjudication
        ↓
resolution.Decision.Apply
        ↓
Persisted call edge
```

本方案只统一“调用目标解析”。导入文件关联、模块关联、路由匹配和合同匹配拥有独立语义，不纳入调用目标决策引擎。

## 二、当前实现基线

| 能力                    | 当前实现                                                     | 判断                                  |
|-----------------------|----------------------------------------------------------|-------------------------------------|
| 运行时请求                 | `resolver/resolution/model.go` 中已有 `Request`             | 已实现，仍依赖 `graph_store.ImportBinding` |
| 候选与决策                 | 已有 `Candidate`、`Decision`                                | 已实现                                 |
| 决策写入                  | 已有 `Decision.Apply`                                      | 已实现，不应新增重复入口                        |
| 候选确定性                 | `normalizeCandidates` 已去重并排序                             | 已实现                                 |
| 单调收敛                  | `RefineCandidates` 已用于主 Resolver 和 crossrepo             | 部分实现，需覆盖全部调用候选阶段                    |
| 动态调用                  | speculative pass 已使用 `CandidateDecision(...).Apply(...)` | 基本统一，截断状态仍直接维护元数据                   |
| 质量指标                  | 已有 `ResolutionMetrics` 和 `ResolutionReport`              | 已实现但职责与生命周期需要明确                     |
| 运行指标存储                | `Resolver.resolutionMetrics` + `TakeResolutionMetrics`   | 存在共享可变状态技术债                         |
| Resolver 文件规模         | 根包 36 个手写非测试 Go 文件，`resolve.go` 约 670 行                  | 违反工程规范                              |
| importlink/modulelink | 直接写 `MetaCandidateIDs`                                   | 属于导入/模块候选，不应接入调用决策引擎                |

当前质量基线：

- Java、Go、Python、TypeScript 跨业务链 8/8 正确确认；
- 已验证 Java 反射、PHP 动态调用和 TypeScript 后端动态分派；
- 总候选边 490，总候选数 492，单边最大候选数 2；
- DVWA 候选数 471，单边最大候选数 1，候选元数据约 244 KB；
- Memory/SQLite 查询一致性、Schema 一致性、完整测试、竞态测试和 `go vet` 已通过。

后续阶段不得无依据突破以上质量和成本基线。

## 三、职责与边界

### 3.1 Parser

Parser 只记录调用名称与形态、接收者与静态类型提示、导入及别名、文件和包等作用域，以及反射和动态成员访问边界。Parser
不负责图范围候选检索、跨仓库匹配或最终目标裁决，避免 11 种语言解析器重复实现全局策略。

### 3.2 Call-target Resolver

调用目标 Resolver 负责：

- 将持久化图事实适配成 `resolution.Request`；
- 按名称、导入、接收者、作用域、工作区和动态证据获取目标候选；
- 过滤不可调用节点，合并并收敛候选；
- 生成 `resolution.Decision`；
- 通过 `Decision.Apply` 更新调用边。

### 3.3 Graph Store

Graph Store 负责持久化节点、边、导入绑定和最终解析状态，不承载候选选择规则。`graph_store.ImportBinding` 是持久化 DTO，不应成为
`resolution` 包的运行时业务契约。

### 3.4 不属于本方案的候选

以下数据虽然可能复用 `MetaCandidateIDs`，但语义不同：

- `enrich/importlink`：导入目标文件候选；
- `enrich/modulelink`：模块关联候选；
- `resolver/contracts`：路由或合同提供者候选。

这些能力应各自在本领域维护约束和测试。未来若消除元数据键复用，应新增领域专用键或结构化候选类型，而不是并入调用 Resolver。

## 四、阶段一：消除运行时契约的存储耦合

### 4.1 修改范围

- `resolver/resolution/model.go`
- `resolver/resolve.go`
- `resolver/resolve_name.go`
- `resolver/resolve_receiver.go`
- `resolver/resolve_reexports.go`
- 对应测试

### 4.2 模型调整

在 `resolver/resolution` 中新增纯运行时导入约束，替代 `Request.Binding *graph_store.ImportBinding` 和独立的
`BindingTargetID`：

```go
type ImportConstraint struct {
    LocalName           string
    ImportedName        string
    ImportPath          string
    DeclaredPackageName string
    TargetFileID        string
    BindingKind         string
    ResolutionSource    string
    Origin              string
    ModuleClass         basetypes.ModuleClass
    ResolutionState     basetypes.ResolutionState
}
```

`Request` 调整为：

```go
type Request struct {
    Edge     *basetypes.Edge
    Caller   *basetypes.Node
    Target   basetypes.ToNode
    Import   *ImportConstraint
    Receiver ReceiverConstraint
    Scope    Scope
    Call     CallShape
}
```

约束：

- `Edge`、`Node` 和 `ToNode` 属于图领域模型，可继续用于运行时契约；本阶段只解除具体存储包依赖。
- 不复制已经存在于 `Scope` 的字段。
- 不增加与 `Request` 重复的 `UnresolvedFact`。
- 不将完整 `ImportBinding` 原样搬入运行时模型，只保留解析实际使用的字段。

### 4.3 迁移步骤

1. 新增 `ImportConstraint` 及等价映射测试；
2. 在 `newResolutionRequest` 中完成持久化绑定到运行时约束的适配；
3. 修改 `importedSymbolFromRequest` 只读取运行时约束；
4. 迁移所有 `request.Binding` 和 `BindingTargetID` 调用；
5. 删除 `resolver/resolution` 对 `graph_store` 的 import；
6. 检查依赖方向和循环依赖。

### 4.4 验收标准

- `resolver/resolution` 不再导入 `graph/graph_store`；
- 请求测试完整断言导入约束字段；
- TypeScript 相对导入、别名导入和遮蔽导入不回退；
- Go 同包无导入调用不受影响；
- Memory/SQLite 结果一致。

## 五、阶段二：收口调用候选决策

### 5.1 原则

现有 `CandidateDecision`、`ResolvedDecision` 和 `Decision.Apply` 已经构成主干。本阶段加固现有实现，不新增平行的
`DecisionEngine` 或 `ApplyDecision`。

优先使用普通函数和现有方法迁移，不预先引入全局 `CandidateProvider` 接口。只有出现需要注册、替换或独立测试的多个同构实现时，才在消费方定义最小接口。

### 5.2 修改范围

- `resolver/resolution/decision.go`
- `resolver/candidate_meta.go`
- `resolver/method_set.go`
- `resolver/crossrepo/candidate_meta.go`
- `resolver/crossrepo/resolve.go`
- `resolver/passes/speculative.go`
- 对应测试

### 5.3 决策不变量

1. resolved 目标不能被后续弱证据降级；
2. 已有调用候选默认只能保持或缩小；
3. 空交集表示证据冲突，应保留原候选并记录冲突，不能用不相交集合覆盖；
4. 候选扩大必须由显式策略授权，并记录来源和理由；
5. 调用候选只允许可调用节点；
6. 候选按规范 ID 去重并稳定排序；
7. 无候选时保留 unresolved 边界；
8. 候选被截断时保留总数、原因和边界状态；
9. 多次运行幂等，提供器迭代顺序不影响稳定结果。

### 5.4 具体修改

1. 将“已有候选 + 新候选”封装为单一纯函数，返回未激活、收窄、保持或冲突状态；
2. 在决策构造阶段集中执行可调用类型过滤；
3. 扩展 `Decision` 或应用结果表达候选冲突和截断；
4. 将 speculative pass 中直接维护候选 ID、证据和数量的逻辑迁入决策入口；
5. 保留动态机制等领域元数据，但候选集合只由决策入口写入；
6. 检查所有 `EdgeCalls` 候选写入，禁止绕过 `Decision.Apply`；
7. 不修改 importlink、modulelink 和 router candidate 的领域写入。

### 5.5 验收标准

- 非测试代码中的调用边候选仅由决策入口写入；
- crossrepo 与 dynamic dispatch 遵守相同单调规则；
- resolved、candidate、truncated、conflict、unresolved 均有测试；
- 增加候选顺序置换和重复运行幂等测试；
- DVWA 最大候选数不高于 1、总候选数不高于 471；
- 不新增错误确定边。

## 六、阶段三：完善边状态更新

### 6.1 目标

加固现有 `Decision.Apply`，确保以下字段作为一个一致决策更新：

- `To`、`ResolutionState`、`ResolutionEvidence` 和 `Origin`；
- 候选 ID、数量、来源和证据；
- resolver reason；
- 候选冲突或截断状态。

这里的“一致”指内存对象的决策一致性，不要求新增数据库事务；持久化继续使用现有边重写和批量重索引机制。

### 6.2 必须修正的细节

- 候选为空时不能固定写入 `ResolverReasonAmbiguousFallback`，应使用真实决策原因；
- resolved 决策必须清理全部过时候选投影；
- unresolved/truncated 决策不得遗留上一次状态的冲突字段；
- `Decision.Apply` 应返回结构化应用结果，以区分未变化、状态变化、目标变化和需要重索引；
- 图查询派生状态与边上持久化 `ResolutionState` 应在注释中明确区分。

### 6.3 验收标准

- 表驱动测试覆盖全部合法状态转换；
- 非法组合返回错误或在构造阶段不可表达；
- 重复应用同一决策不产生变化；
- Memory/SQLite 对更新后边的查询结果一致。

## 七、阶段四：修正指标生命周期与语义

### 7.1 保留两个指标模型

当前两个模型语义不同，不应机械合并：

- `ResolutionMetrics`：一次 Resolver/Pipeline 运行的候选成本、状态和耗时；
- `ResolutionReport`：从最终图快照计算的质量分布和门槛。

使用组合结果表达一次运行：

```go
type RunResult struct {
    Resolved int
    Metrics  ResolutionMetrics
}
```

### 7.2 修改范围

- `resolver/resolver.go`
- `resolver/resolve.go`
- `resolver/report.go`
- `resolver/pipeline/run.go`
- Pipeline 结果定义文件
- `indexer/result.go`
- 对应测试

### 7.3 具体修改

1. 新增 `ResolveAllResult(ctx) (RunResult, error)` 核心入口；
2. Pipeline 直接消费 `RunResult.Metrics`；
3. 删除 Pipeline 中调用后立即丢弃 `TakeResolutionMetrics()` 的行为；
4. 内部调用迁移后删除 `Resolver.resolutionMetrics` 和 `TakeResolutionMetrics`；
5. 将 `ResolutionMetrics.Duration` 明确为 `ResolutionDuration`；
6. Pipeline 使用 pass timing 和 `PipelineDuration` 表达阶段与总耗时；
7. `BuildResolutionReport` 继续从最终图快照生成质量报告；
8. 外部输出需要两类信息时使用明确命名的独立字段。

项目处于开发阶段，完成内部迁移后不保留旧 API，不实施旧数据库迁移。

### 7.4 验收标准

- Resolver 不保存“最近一次运行”的可变指标；
- 同一 Resolver 实例的并发边界有明确测试；
- Resolution、Pipeline 和图快照质量的统计语义不再混用；
- JSON 输出字段与文档一致；
- 现有质量阈值测试通过。

## 八、阶段五：治理 Resolver 包规模

### 8.1 当前问题

Resolver 根包当前有 36 个手写非测试 Go 文件，超过每包 15 个文件限制；`resolve.go` 约 670 行，也超过单文件 400 行。只拆
`resolve.go` 会增加根包文件数，不能解决根因。

### 8.2 包边界原则

先完成阶段一至四，使契约稳定，再迁移包。禁止通过增加 `helper`、`util` 文件规避限制。

建议目标职责：

```text
resolver/                    对外门面、组合和稳定 DTO
resolver/resolution/         Request/Candidate/Decision 纯规则
resolver/calltarget/         调用目标解析编排与索引上下文
resolver/receiver/           接收者、方法集和工厂返回类型解析
resolver/symbol/             名称、导入、别名、重导出和内建符号解析
resolver/synthetic/          未匹配目标和外部目标物化策略
resolver/quality/            最终图质量报告与阈值
resolver/passes/             已有独立图转换阶段
resolver/crossrepo/          已有跨仓库解析能力
```

依赖方向：

```text
resolver facade
    ↓
calltarget coordinator
    ├── receiver
    ├── symbol
    ├── synthetic
    └── resolution

quality ──→ graph reader interfaces
passes  ──→ graph reader/writer interfaces
```

`receiver`、`symbol` 和 `synthetic` 不得反向导入 `calltarget`。它们需要的索引能力由消费方定义最小只读接口，并由运行上下文实现。

### 8.3 迁移步骤

1. 输出根包文件到目标能力的映射表并检查循环依赖；
2. 先迁移依赖少的 `quality`；
3. 迁移 symbol/synthetic 的纯决策函数；
4. 抽取 receiver 所需最小查询接口并迁移接收者规则；
5. 将剩余索引和流程编排迁移到 `calltarget`；
6. 根 `resolver` 只保留门面、构造和组合；
7. 更新测试位置并保留跨包契约测试；
8. 检查每包不超过 15 个手写非测试文件、每文件不超过 400 行。

若迁移需要暴露大量 `ResolverContext` 状态或产生宽接口，应停止并先设计能力输入 DTO，不得为满足规模规范制造高耦合公共接口。

### 8.4 验收标准

- 所有相关包符合文件数量和行数规范；
- 包依赖单向且无循环；
- 根包只承担门面和组合；
- 结构迁移提交不包含解析策略变化；
- 全量测试和真实项目基线不回退。

## 九、自动化回归矩阵

| 阶段     | 必跑测试                                       |
|--------|--------------------------------------------|
| 运行时契约  | resolution、导入绑定、名称/接收者/重导出测试               |
| 候选收口   | resolution、crossrepo、speculative、候选顺序和幂等测试 |
| 状态更新   | Decision 状态转换、Memory/SQLite 更新一致性测试        |
| 指标生命周期 | resolver、pipeline、indexer 输出和并发测试          |
| 包拆分    | 相关包测试、依赖方向、循环依赖和规模检查                       |

最终使用项目规定的固定 `GOCACHE` 和 `GOMODCACHE` 执行：

1. `./script/go-test-workspace.ps1 -CountOne`；
2. 四个 Go module 分别执行 `go vet ./...`；
3. parser 和 codeindex 关键包执行 `go test -race`；
4. Memory/SQLite 查询一致性和 Schema 一致性测试；
5. `mgsast/testdata` 的 11 种语言基础回归；
6. Java、Go、Python、TypeScript 跨业务模块调用回归；
7. Java 反射、PHP 动态调用、TypeScript 后端动态分派回归；
8. 显式前端构建验证，消除此前 npm 文件锁导致的未验证边界。

完整测试是最终验收标准；短模式只用于阶段内反馈。

## 十、真实项目质量与成本评估

### 10.1 样本

在现有 fixture 和 DVWA 外，至少增加一个中大型单仓多模块后端项目、一个同工作区多仓库项目和一个 TypeScript 后端项目。JavaScript
前端只验证当前能力不回退。

### 10.2 指标

- 已知业务链召回率和抽样确定边误报率；
- confirmed、candidate、unresolved 数量；
- 按候选来源分类的边数；
- 单边最大候选数；
- 候选元数据总量和单边最大值；
- Resolver 与 Pipeline 分阶段耗时；
- 峰值内存；
- Memory/SQLite 输出差异。

### 10.3 质量门槛

- 现有跨业务链 8/8 不得回退；
- 不得新增错误确定边；
- DVWA 候选数不得超过 471，单边最大候选数不得超过 1；
- 全局单边最大候选数不得超过 2；
- 候选元数据不得超过当前基线，除非漏报改善有可量化收益；
- 性能或内存增长必须说明质量收益；
- 任一门槛回退时停止后续阶段并定位根因。

## 十一、风险与控制

| 风险                    | 控制措施                         |
|-----------------------|------------------------------|
| ImportConstraint 漏字段  | 先添加等价映射契约测试，再迁移消费者           |
| 单调规则阻止有效新证据           | 区分收窄、冲突和显式授权扩大，并记录原因         |
| 非调用候选被错误统一            | 以 `EdgeCalls` 和领域职责作为迁移边界    |
| Decision.Apply 导致边键失效 | 返回结构化结果，统一触发现有重索引机制          |
| 指标迁移丢失 Pipeline 数据    | 先增加 `RunResult`，迁移消费方后删除共享状态 |
| 包拆分产生循环依赖             | 接口定义在消费方，迁移前输出依赖图            |
| 结构重构掩盖质量回退            | 行为迁移与包移动分开提交，每步跑质量基线         |
| 候选元数据继续增长             | 保留数量和字节门槛，超阈值即停止             |

回滚单位以阶段提交为边界。禁止将运行时模型迁移、解析策略变化、包拆分和指标重构混入同一提交。

## 十二、暂缓事项

当前不实施：

- 独立 UNRS 持久化表；
- 与 `resolution.Request` 重复的 `UnresolvedFact`；
- Parser 整体包拆分；
- 无数据支撑的候选元数据压缩；
- JavaScript 前端复杂动态分派增强；
- 全量框架特例；
- 无评估依据的 crossrepo 规则删除；
- 为架构形式预先增加 Provider 注册框架。

只有在未解析事实需要跨索引长期保存、独立审计或异步消费、多版本解析尝试，或者边元数据已被测量证明是主要瓶颈时，才重新评估独立
UNRS 表。

## 十三、最终实施顺序

1. 建立当前测试和真实项目指标快照；
2. 引入纯运行时 `ImportConstraint`，移除 resolution → graph_store 依赖；
3. 加固候选收敛并迁移 speculative 截断写入；
4. 完善 `Decision.Apply` 状态转换和结构化应用结果；
5. 引入 `RunResult`，移除 Resolver 共享指标状态；
6. 按稳定业务能力拆分 Resolver 包；
7. 执行完整测试、竞态测试、静态检查和前端构建；
8. 运行真实项目评估并对照质量门槛；
9. 更新实施记录和质量报告后提交最终验收结果。

只有前一阶段达到验收标准才进入下一阶段。若真实数据推翻设计假设，应保留正确职责边界并修正候选策略，不能为形式上的架构纯度牺牲解析精度。
